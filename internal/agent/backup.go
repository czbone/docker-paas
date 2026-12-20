package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"docker-paas/internal/backup"
	"docker-paas/internal/jobspec"
	"docker-paas/internal/store"
)

const backupTimeout = 119 * time.Minute

// Backup runs a system or application backup.
func (a *Agent) Backup(ctx context.Context, jobID string, payload jobspec.Backup) Result {
	cfg, err := a.client.BackupConfig(ctx, jobID)
	if err != nil {
		return failedResult("バックアップ設定を取得できませんでした", "")
	}
	stage := filepath.Join(a.runner.WorkDir, "backup-"+payload.SnapshotID)
	defer os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return failedResult("作業ディレクトリを作れませんでした", "")
	}
	warnings := []string{}
	units := []string{}
	snapPayload := map[string]any{}
	stopped := []string{}
	if payload.Kind == "system" {
		warn, err := a.stageSystem(ctx, stage)
		warnings = append(warnings, warn...)
		if err != nil {
			return failedResult(err.Error(), strings.Join(warnings, "\n"))
		}
		units = []string{"system"}
	} else {
		warn, gotUnits, body, names, err := a.stageApplication(ctx, stage, cfg)
		warnings = append(warnings, warn...)
		units = gotUnits
		snapPayload = body
		stopped = names
		if err != nil {
			_ = a.restartStopped(ctx, cfg, stopped)
			return failedResult(err.Error(), strings.Join(warnings, "\n"))
		}
	}
	id, err := resticBackup(ctx, cfg, stage, payload.Kind, payload.ApplicationID)
	if err != nil {
		_ = a.restartStopped(ctx, cfg, stopped)
		return failedResult("Restic への保存に失敗しました", err.Error())
	}
	_ = resticForget(ctx, cfg)
	if err := a.restartStopped(ctx, cfg, stopped); err != nil {
		return Result{Status: "failed", Error: "再起動に失敗しました", Warnings: warnings, ObservedStatus: "unknown"}
	}
	raw, _ := json.Marshal(snapPayload)
	return Result{
		Status:           "succeeded",
		ResticSnapshotID: id,
		Warnings:         warnings,
		Units:            units,
		SnapshotPayload:  raw,
		Logs:             strings.Join(warnings, "\n"),
	}
}

// Restore restores selected units from a snapshot.
func (a *Agent) Restore(ctx context.Context, jobID string, payload jobspec.Restore) Result {
	cfg, err := a.client.BackupConfig(ctx, jobID)
	if err != nil {
		return failedResult("復元設定を取得できませんでした", "")
	}
	if cfg.Snapshot == nil || cfg.Snapshot.ResticSnapshotID == "" {
		return failedResult("スナップショットがありません", "")
	}
	stage := filepath.Join(a.runner.WorkDir, "restore-"+payload.RestoreID)
	defer os.RemoveAll(stage)
	if err := resticRestore(ctx, cfg, cfg.Snapshot.ResticSnapshotID, stage); err != nil {
		return failedResult("スナップショットを取得できませんでした", err.Error())
	}
	wasRunning := cfg.ObservedStatus == "running"
	stopped, err := a.stopForRestore(ctx, cfg)
	if err != nil {
		return failedResult("復元前の停止に失敗しました", err.Error())
	}
	done := []string{}
	for _, unit := range payload.Units {
		if err := a.restoreUnit(ctx, cfg, stage, unit); err != nil {
			_ = a.restartAfterRestore(ctx, cfg, wasRunning, stopped)
			return Result{Status: "failed", Error: "Restore は選択した項目をすべて戻せなかったため失敗にしました", Units: done, RestorePhase: "failed", ObservedStatus: cfg.ObservedStatus}
		}
		done = append(done, unit)
	}
	if err := a.restartAfterRestore(ctx, cfg, wasRunning, stopped); err != nil {
		return Result{Status: "failed", Error: "再起動に失敗しました", Units: done, RestorePhase: "failed", ObservedStatus: "unknown"}
	}
	observed := "missing"
	if wasRunning {
		observed = "running"
	}
	return Result{Status: "succeeded", Units: done, RestorePhase: "succeeded", ObservedStatus: observed}
}

func (a *Agent) stageSystem(ctx context.Context, stage string) ([]string, error) {
	warnings := []string{}
	postgres, err := a.postgresContainer(ctx)
	if err != nil {
		return warnings, fmt.Errorf("PostgreSQL の論理バックアップに失敗しました")
	}
	if _, err := a.engine.Exec(ctx, postgres, []string{"pg_dump", "-U", "dockerpaas", "-d", "dockerpaas", "-Fc", "-f", "/tmp/docker-paas-system.dump"}, nil); err != nil {
		return warnings, fmt.Errorf("PostgreSQL の論理バックアップに失敗しました")
	}
	if err := a.engine.CopyFromContainer(ctx, postgres, "/tmp/docker-paas-system.dump", filepath.Join(stage, "postgres.dump")); err != nil {
		return warnings, fmt.Errorf("PostgreSQL の論理バックアップに失敗しました")
	}
	dataDir := os.Getenv("SYSTEM_DATA_DIR")
	if dataDir == "" {
		dataDir = "/var/lib/docker-paas/host-data"
	}
	if err := copyTree(dataDir, filepath.Join(stage, "host-data"), &warnings); err != nil {
		warnings = append(warnings, "インストーラ配置を一部取得できませんでした")
	}
	acme := os.Getenv("ACME_DIR")
	if acme == "" {
		acme = "/letsencrypt"
	}
	if err := copyTree(acme, filepath.Join(stage, "acme"), &warnings); err != nil {
		warnings = append(warnings, "ACME 設定を一部取得できませんでした")
	}
	return warnings, nil
}

func (a *Agent) postgresContainer(ctx context.Context) (string, error) {
	if name := os.Getenv("POSTGRES_CONTAINER"); name != "" {
		return name, nil
	}
	if id, err := a.engine.FindComposePostgres(ctx); err == nil && id != "" {
		return id, nil
	}
	return "docker-paas-postgres-1", nil
}

func (a *Agent) stageApplication(ctx context.Context, stage string, cfg store.BackupConfig) ([]string, []string, map[string]any, []string, error) {
	warnings := []string{}
	units := []string{"settings", "env", "secrets"}
	body := map[string]any{
		"cpu_limit":        cfg.CPULimit,
		"memory_limit_mib": cfg.MemoryLimitMiB,
		"env":              cfg.Env,
		"secrets":          cfg.SecretCipher,
	}
	raw, _ := json.Marshal(body)
	if err := os.WriteFile(filepath.Join(stage, "settings.json"), raw, 0o600); err != nil {
		return warnings, units, body, nil, err
	}
	stopped := []string{}
	needStop := cfg.Mode == "cold" || cfg.Settings.DirectoryMode == "cold" || (cfg.Settings.DatabaseEnabled && cfg.Settings.DatabaseMode == "cold")
	if needStop && cfg.ObservedStatus == "running" {
		names, err := a.stopApplication(ctx, cfg)
		if err != nil {
			return warnings, units, body, names, err
		}
		stopped = names
	}
	seen := map[string]bool{}
	for _, dir := range cfg.Settings.Directories {
		vol := matchVolume(cfg, dir)
		if vol == "" {
			return warnings, units, body, stopped, fmt.Errorf("named Volume に無いディレクトリはバックアップできません: %s", dir)
		}
		if seen[vol] {
			continue
		}
		seen[vol] = true
		dest := filepath.Join(stage, "volumes", vol)
		if err := a.engine.CopyVolumeToDir(ctx, vol, dest); err != nil {
			warnings = append(warnings, "Volume を取得できませんでした: "+vol)
			continue
		}
		units = append(units, "volume:"+vol)
	}
	if cfg.Settings.DatabaseEnabled {
		dbWarn, unit, err := a.stageDatabase(ctx, stage, cfg)
		warnings = append(warnings, dbWarn...)
		if err != nil {
			return warnings, units, body, stopped, err
		}
		if unit != "" {
			units = append(units, unit)
		}
	}
	return warnings, units, body, stopped, nil
}

func (a *Agent) stageDatabase(ctx context.Context, stage string, cfg store.BackupConfig) ([]string, string, error) {
	warnings := []string{}
	name, err := a.databaseContainer(ctx, cfg)
	if err != nil {
		return warnings, "", fmt.Errorf("Database コンテナが見つかりません")
	}
	if cfg.Settings.DatabaseMode == "cold" {
		if cfg.ObservedStatus == "running" {
			if err := a.engine.StopNamed(ctx, name); err != nil {
				return warnings, "", err
			}
		}
		vol := matchVolume(cfg, cfg.Settings.DatabaseDataPath)
		if vol == "" {
			return warnings, "", fmt.Errorf("Database のデータ Volume が見つかりません")
		}
		if err := a.engine.CopyVolumeToDir(ctx, vol, filepath.Join(stage, "database-cold")); err != nil {
			return warnings, "", err
		}
		return warnings, "database_cold", nil
	}
	timeout := 3600
	if cfg.Settings.CustomTimeoutSec != nil {
		timeout = *cfg.Settings.CustomTimeoutSec
	}
	dumpCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()
	cmd, out := databaseDumpCommand(cfg)
	if _, err := a.engine.Exec(dumpCtx, name, cmd, nil); err != nil {
		if cfg.Settings.DatabaseKind == "mariadb" {
			fallback := []string{"mysqldump", "--single-transaction", "--result-file=" + out, "--all-databases"}
			if _, ferr := a.engine.Exec(dumpCtx, name, fallback, nil); ferr != nil {
				return warnings, "", fmt.Errorf("Database の標準または指定コマンドがありません")
			}
		} else {
			return warnings, "", fmt.Errorf("Database の標準または指定コマンドがありません")
		}
	}
	if err := a.engine.CopyFromContainer(dumpCtx, name, out, filepath.Join(stage, "database.dump")); err != nil {
		return warnings, "", err
	}
	return warnings, "database_logical", nil
}

func databaseDumpCommand(cfg store.BackupConfig) ([]string, string) {
	out := cfg.Settings.CustomOutput
	if out == "" {
		out = "/tmp/docker-paas-db.dump"
	}
	if cfg.Settings.DatabaseKind == "custom" {
		cmd := []string{cfg.Settings.CustomExecutable}
		cmd = append(cmd, cfg.Settings.CustomArgs...)
		return cmd, out
	}
	switch cfg.Settings.DatabaseKind {
	case "mysql":
		return []string{"mysqldump", "--single-transaction", "--result-file=" + out, "--all-databases"}, out
	case "mariadb":
		return []string{"mariadb-dump", "--single-transaction", "--result-file=" + out, "--all-databases"}, out
	default:
		return []string{"pg_dump", "-Fc", "-f", out}, out
	}
}

func (a *Agent) restoreUnit(ctx context.Context, cfg store.BackupConfig, stage, unit string) error {
	switch {
	case unit == "settings" || unit == "env" || unit == "secrets":
		return nil
	case strings.HasPrefix(unit, "volume:"):
		vol := strings.TrimPrefix(unit, "volume:")
		return a.engine.CopyDirToVolume(ctx, filepath.Join(stage, "volumes", vol), vol)
	case unit == "database_logical":
		return a.restoreLogicalDatabase(ctx, cfg, stage)
	case unit == "database_cold":
		vol := matchVolume(cfg, cfg.Settings.DatabaseDataPath)
		if vol == "" {
			return fmt.Errorf("Database のデータ Volume が見つかりません")
		}
		return a.engine.CopyDirToVolume(ctx, filepath.Join(stage, "database-cold"), vol)
	default:
		return fmt.Errorf("選択できない項目です")
	}
}

func (a *Agent) restoreLogicalDatabase(ctx context.Context, cfg store.BackupConfig, stage string) error {
	name, err := a.databaseContainer(ctx, cfg)
	if err != nil {
		return err
	}
	src := filepath.Join(stage, "database.dump")
	if err := a.engine.CopyToContainer(ctx, name, "/tmp", src); err != nil {
		return err
	}
	remote := "/tmp/" + filepath.Base(src)
	env, _ := a.engine.ContainerEnv(ctx, name)
	switch cfg.Settings.DatabaseKind {
	case "mysql":
		raw, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		_, err = a.engine.Exec(ctx, name, []string{"mysql"}, raw)
		return err
	case "mariadb":
		raw, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		_, err = a.engine.Exec(ctx, name, []string{"mariadb"}, raw)
		if err != nil {
			_, err = a.engine.Exec(ctx, name, []string{"mysql"}, raw)
		}
		return err
	default:
		db := env["PGDATABASE"]
		if db == "" {
			db = "postgres"
		}
		_, err = a.engine.Exec(ctx, name, []string{"pg_restore", "--clean", "--if-exists", "-d", db, remote}, nil)
		return err
	}
}

func (a *Agent) databaseContainer(ctx context.Context, cfg store.BackupConfig) (string, error) {
	if cfg.Runtime == "compose" {
		return a.engine.FindComposeService(ctx, cfg.ApplicationID, cfg.Settings.DatabaseService, cfg.PublishedService)
	}
	return cfg.ContainerName, nil
}

func (a *Agent) stopApplication(ctx context.Context, cfg store.BackupConfig) ([]string, error) {
	if cfg.Runtime == "compose" && cfg.Settings.StopScope == "service" && cfg.Settings.DatabaseService != "" {
		id, err := a.engine.FindComposeService(ctx, cfg.ApplicationID, cfg.Settings.DatabaseService, cfg.PublishedService)
		if err != nil {
			return nil, err
		}
		if err := a.engine.StopNamed(ctx, id); err != nil {
			return nil, err
		}
		return []string{id}, nil
	}
	if cfg.Runtime == "compose" {
		names, err := a.engine.ListAppContainers(ctx, cfg.ApplicationID)
		if err != nil {
			return nil, err
		}
		stopped := []string{}
		for _, name := range names {
			if err := a.engine.StopNamed(ctx, name); err != nil {
				return stopped, err
			}
			stopped = append(stopped, name)
		}
		return stopped, nil
	}
	if err := a.engine.StopNamed(ctx, cfg.ContainerName); err != nil {
		return nil, err
	}
	return []string{cfg.ContainerName}, nil
}

func (a *Agent) stopForRestore(ctx context.Context, cfg store.BackupConfig) ([]string, error) {
	if cfg.ObservedStatus != "running" {
		return nil, nil
	}
	return a.stopApplication(ctx, cfg)
}

func (a *Agent) restartStopped(ctx context.Context, cfg store.BackupConfig, stopped []string) error {
	if cfg.Kind == "system" || cfg.ObservedStatus != "running" {
		return nil
	}
	for _, name := range stopped {
		if err := a.engine.StartNamed(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

func (a *Agent) restartAfterRestore(ctx context.Context, cfg store.BackupConfig, wasRunning bool, stopped []string) error {
	if !wasRunning {
		return nil
	}
	if len(stopped) == 0 {
		return a.engine.StartNamed(ctx, cfg.ContainerName)
	}
	for _, name := range stopped {
		if err := a.engine.StartNamed(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

func matchVolume(cfg store.BackupConfig, path string) string {
	for _, vol := range cfg.Volumes {
		if vol.Path == path || strings.HasPrefix(path, strings.TrimRight(vol.Path, "/")+"/") {
			return vol.DockerName
		}
	}
	return ""
}

func copyTree(src, dest string, warnings *[]string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory")
	}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			*warnings = append(*warnings, "取得できないファイルをスキップしました")
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return nil
		}
		target := filepath.Join(dest, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			*warnings = append(*warnings, "取得できないファイルをスキップしました: "+rel)
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o600)
	})
}

func resticBackup(ctx context.Context, cfg store.BackupConfig, stage, kind, appID string) (string, error) {
	if err := resticInit(ctx, cfg); err != nil {
		return "", err
	}
	args := []string{"backup", ".", "--json", "--tag", kind}
	if appID != "" {
		args = append(args, "--tag", appID)
	}
	out, err := resticIn(ctx, cfg, stage, args...)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		var body struct {
			MessageType string `json:"message_type"`
			SnapshotID  string `json:"snapshot_id"`
		}
		if json.Unmarshal([]byte(line), &body) == nil && body.SnapshotID != "" {
			return body.SnapshotID, nil
		}
	}
	return strings.TrimSpace(out), nil
}

func resticRestore(ctx context.Context, cfg store.BackupConfig, snapshot, dest string) error {
	_, err := restic(ctx, cfg, "restore", snapshot, "--target", dest)
	return err
}

func resticForget(ctx context.Context, cfg store.BackupConfig) error {
	_, err := restic(ctx, cfg, "forget", "--keep-daily", "7", "--keep-weekly", "4", "--keep-monthly", "12", "--prune")
	return err
}

func resticInit(ctx context.Context, cfg store.BackupConfig) error {
	_, err := restic(ctx, cfg, "snapshots")
	if err == nil {
		return nil
	}
	_, err = restic(ctx, cfg, "init")
	return err
}

func restic(ctx context.Context, cfg store.BackupConfig, args ...string) (string, error) {
	return resticIn(ctx, cfg, "", args...)
}

func resticIn(ctx context.Context, cfg store.BackupConfig, dir string, args ...string) (string, error) {
	repo := backup.RepositoryURL(cfg.Endpoint, cfg.Bucket, cfg.Prefix)
	cmd := exec.CommandContext(ctx, "restic", append([]string{"-r", repo}, args...)...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(),
		"AWS_ACCESS_KEY_ID="+cfg.AccessKey,
		"AWS_SECRET_ACCESS_KEY="+cfg.SecretKey,
		"AWS_DEFAULT_REGION="+cfg.Region,
		"RESTIC_PASSWORD="+cfg.ResticPassword,
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

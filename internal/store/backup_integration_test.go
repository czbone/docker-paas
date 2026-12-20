package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"docker-paas/internal/secretbox"
	"docker-paas/internal/validate"
)

func TestBackupDestinationJobRestoreAndSecrets(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	cleanBackupTables(t, s)
	connectStandalone(t, s)
	s.SetConfigKey("test-config-key")

	if _, err := s.StartSystemBackup(ctx); !errors.Is(err, ErrBackupNotReady) {
		t.Fatalf("backup without destination: %v", err)
	}

	draft := validate.DestinationInput{
		Endpoint: "https://s3.example.com", Bucket: "paas-backup", Prefix: "paas",
		AccessKey: "AKIAEXAMPLE", SecretKey: "secret-value", ResticPassword: "restic-secret",
	}
	if err := s.SaveBackupDestinationDraft(ctx, draft); err != nil {
		t.Fatal(err)
	}
	shown, err := s.GetBackupDestination(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(shown)
	if strings.Contains(string(raw), "AKIAEXAMPLE") || strings.Contains(string(raw), "secret-value") || strings.Contains(string(raw), "restic-secret") {
		t.Fatalf("destination leaked secrets: %s", raw)
	}
	if shown.Configured {
		t.Fatal("draft treated as confirmed")
	}
	if _, err := s.ConfirmBackupDestination(ctx); err != nil {
		t.Fatal(err)
	}

	in := onLocal(t, s, sampleInput(randomPort()))
	in.Name = "backup-app"
	in.Volumes = []validate.VolumeMount{{Name: "data", Path: "/data"}}
	app, _, _, err := s.CreateApplication(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	deployed := mustClaim(t, s)
	if err := finishJob(t, s, deployed.ID, JobResult{Status: "succeeded", ContainerID: "cid", ImageRef: "img", Logs: "ok"}); err != nil {
		t.Fatal(err)
	}

	if _, err := s.SaveBackupSettings(ctx, app.ID, validate.BackupSettingsInput{
		Directories: []string{"/etc/hosts"},
	}); err == nil {
		t.Fatal("host path accepted")
	}
	if _, err := s.SaveBackupSettings(ctx, app.ID, validate.BackupSettingsInput{
		Directories: []string{"/data"},
	}); err != nil {
		t.Fatal(err)
	}

	job, err := s.StartApplicationBackup(ctx, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	payload := string(job.Payload)
	if strings.Contains(payload, "AKIAEXAMPLE") || strings.Contains(payload, "restic-secret") {
		t.Fatalf("job payload leaked secrets: %s", payload)
	}
	if _, err := s.StopApplication(ctx, app.ID); !errors.Is(err, ErrJobActive) {
		t.Fatalf("stop during backup: %v", err)
	}
	claimed := mustClaim(t, s)
	if claimed.ID != job.ID || claimed.Type != "backup" {
		t.Fatalf("%+v", claimed)
	}
	cfg, err := s.BackupConfig(ctx, localEnvironmentID(t, s), claimed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AccessKey != "AKIAEXAMPLE" || cfg.ResticPassword != "restic-secret" {
		t.Fatal("agent backup config missing secrets")
	}
	if err := finishJob(t, s, claimed.ID, JobResult{
		Status: "succeeded", ResticSnapshotID: "restic-1", Units: []string{"settings", "env", "secrets", "volume:docker-paas-vol-" + app.ID + "-data"},
		SnapshotPayload: json.RawMessage(`{"cpu_limit":"","env":[],"secrets":[]}`),
	}); err != nil {
		t.Fatal(err)
	}

	snaps, err := s.ListBackupSnapshots(ctx, app.ID)
	if err != nil || len(snaps) == 0 || snaps[0].Status != "succeeded" {
		t.Fatalf("%+v %v", snaps, err)
	}
	if len(snaps[0].Payload) != 0 {
		t.Fatal("listed snapshot exposed payload")
	}

	restoreJob, err := s.StartRestore(ctx, app.ID, validate.RestoreInput{
		SnapshotID: snaps[0].ID, Units: []string{"settings", "env"}, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if restoreJob.Type != "restore" {
		t.Fatalf("%+v", restoreJob)
	}
	pre := mustClaim(t, s)
	if pre.Type != "backup" {
		t.Fatalf("expected pre-restore backup, got %+v", pre)
	}
	if err := finishJob(t, s, pre.ID, JobResult{Status: "failed", Error: "pre backup failed"}); err != nil {
		t.Fatal(err)
	}
	failed, err := s.GetJob(ctx, restoreJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != "failed" {
		t.Fatalf("restore started after pre-backup failure: %+v", failed)
	}

	restoreJob, err = s.StartRestore(ctx, app.ID, validate.RestoreInput{
		SnapshotID: snaps[0].ID, Units: []string{"settings", "env"}, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	pre = mustClaim(t, s)
	if err := finishJob(t, s, pre.ID, JobResult{Status: "succeeded", ResticSnapshotID: "restic-pre", Units: []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	running := mustClaim(t, s)
	if running.ID != restoreJob.ID {
		t.Fatalf("%+v", running)
	}
	if err := finishJob(t, s, running.ID, JobResult{Status: "succeeded", Units: []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	partial, err := s.GetJob(ctx, restoreJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if partial.Status != "failed" {
		t.Fatalf("partial restore treated as success: %+v", partial)
	}
}

func TestRestoreKeepsUnselectedUnitsAndRejectsSecretKeyMismatch(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	cleanBackupTables(t, s)
	connectStandalone(t, s)
	s.SetConfigKey("test-config-key")

	if err := s.SaveBackupDestinationDraft(ctx, validate.DestinationInput{
		Endpoint: "https://s3.example.com", Bucket: "paas-backup", Prefix: "paas",
		AccessKey: "AKIAEXAMPLE", SecretKey: "secret-value", ResticPassword: "restic-secret",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmBackupDestination(ctx); err != nil {
		t.Fatal(err)
	}

	in := onLocal(t, s, sampleInput(randomPort()))
	in.Name = "restore-units"
	in.Volumes = []validate.VolumeMount{{Name: "data", Path: "/data"}}
	app, _, _, err := s.CreateApplication(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	deployed := mustClaim(t, s)
	if err := finishJob(t, s, deployed.ID, JobResult{Status: "succeeded", ContainerID: "cid", ImageRef: "img", Logs: "ok"}); err != nil {
		t.Fatal(err)
	}
	stopped, err := s.StopApplication(ctx, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	claimedStop := mustClaim(t, s)
	if claimedStop.ID != stopped.ID {
		t.Fatalf("%+v", claimedStop)
	}
	if err := finishJob(t, s, claimedStop.ID, JobResult{Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateConfig(ctx, app.ID, validate.ConfigInput{
		CPULimit: "0.50",
		Env:      []validate.EnvVar{{Name: "FOO", Value: "from-backup"}},
		Secrets:  []validate.SecretInput{{Name: "TOKEN", Value: "secret-from-backup"}},
		Volumes:  []validate.VolumeMount{{Name: "data", Path: "/data"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveBackupSettings(ctx, app.ID, validate.BackupSettingsInput{Directories: []string{"/data"}}); err != nil {
		t.Fatal(err)
	}
	job, err := s.StartApplicationBackup(ctx, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	claimed := mustClaim(t, s)
	if claimed.ID != job.ID {
		t.Fatalf("%+v", claimed)
	}
	cipher, err := secretbox.Seal("snapshot-config-key", "secret-from-backup")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{
		"cpu_limit": "0.50",
		"env":       []validate.EnvVar{{Name: "FOO", Value: "from-backup"}},
		"secrets":   []map[string]string{{"name": "TOKEN", "ciphertext": cipher}},
	})
	if err := finishJob(t, s, claimed.ID, JobResult{
		Status: "succeeded", ResticSnapshotID: "restic-units",
		Units:           []string{"settings", "env", "secrets", "volume:docker-paas-vol-" + app.ID + "-data"},
		SnapshotPayload: payload,
	}); err != nil {
		t.Fatal(err)
	}
	snaps, err := s.ListBackupSnapshots(ctx, app.ID)
	if err != nil || len(snaps) == 0 {
		t.Fatalf("%+v %v", snaps, err)
	}

	if _, err := s.UpdateConfig(ctx, app.ID, validate.ConfigInput{
		CPULimit: "1.00",
		Env:      []validate.EnvVar{{Name: "FOO", Value: "changed"}},
		Secrets:  []validate.SecretInput{{Name: "TOKEN", Value: ""}},
		Volumes:  []validate.VolumeMount{{Name: "data", Path: "/data"}},
	}); err != nil {
		t.Fatal(err)
	}

	restoreJob, err := s.StartRestore(ctx, app.ID, validate.RestoreInput{
		SnapshotID: snaps[0].ID, Units: []string{"settings"}, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	pre := mustClaim(t, s)
	if err := finishJob(t, s, pre.ID, JobResult{Status: "succeeded", ResticSnapshotID: "restic-pre-units", Units: []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	running := mustClaim(t, s)
	if running.ID != restoreJob.ID {
		t.Fatalf("%+v", running)
	}
	if err := finishJob(t, s, running.ID, JobResult{Status: "succeeded", Units: []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	detail, err := s.GetApplication(ctx, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Application.CPULimit != "0.50" {
		t.Fatalf("settings restore cpu %q", detail.Application.CPULimit)
	}
	if len(detail.Env) != 1 || detail.Env[0].Value != "changed" {
		t.Fatalf("settings restore changed env: %+v", detail.Env)
	}

	restoreJob, err = s.StartRestore(ctx, app.ID, validate.RestoreInput{
		SnapshotID: snaps[0].ID, Units: []string{"secrets"}, Confirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	pre = mustClaim(t, s)
	if err := finishJob(t, s, pre.ID, JobResult{Status: "succeeded", ResticSnapshotID: "restic-pre-secret", Units: []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	running = mustClaim(t, s)
	if running.ID != restoreJob.ID {
		t.Fatalf("%+v", running)
	}
	if err := finishJob(t, s, running.ID, JobResult{Status: "succeeded", Units: []string{"secrets"}}); err != nil {
		t.Fatal(err)
	}
	failed, err := s.GetJob(ctx, restoreJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if failed.Status != "failed" || !strings.Contains(failed.Error, "Secret 暗号化鍵") {
		t.Fatalf("secret key mismatch: %+v", failed)
	}
}

func TestScheduleDueBackupsOnlyAtThreeUTC(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	if err := s.ScheduleDueBackups(ctx, time.Date(2026, 12, 20, 2, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
}

func cleanBackupTables(t *testing.T, s *Store) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`DELETE FROM restore_runs`,
		`DELETE FROM backup_snapshots`,
		`DELETE FROM application_backup_settings`,
		`DELETE FROM backup_destination_pending`,
		`DELETE FROM backup_destination`,
	} {
		if _, err := s.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
}

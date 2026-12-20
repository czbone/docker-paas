package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
	"docker-paas/internal/secretbox"
	"docker-paas/internal/validate"

	"github.com/jackc/pgx/v5"
)

const destinationID = "default"

// GetBackupDestination returns the confirmed destination without secrets.
func (s *Store) GetBackupDestination(ctx context.Context) (BackupDestination, error) {
	var item BackupDestination
	var verified time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT endpoint, bucket, prefix, region, verified_at
		FROM backup_destination WHERE id=$1
	`, destinationID).Scan(&item.Endpoint, &item.Bucket, &item.Prefix, &item.Region, &verified)
	if errors.Is(err, pgx.ErrNoRows) {
		return BackupDestination{}, nil
	}
	if err != nil {
		return BackupDestination{}, err
	}
	item.Configured = true
	item.VerifiedAt = &verified
	return item, nil
}

// SaveBackupDestinationDraft stores credentials until a connection test succeeds.
func (s *Store) SaveBackupDestinationDraft(ctx context.Context, in validate.DestinationInput) error {
	normalized, err := validate.NormalizeDestination(in, false)
	if err != nil {
		return err
	}
	if s.configKey == "" {
		return ErrInvalid
	}
	current, err := s.loadDestinationSecrets(ctx, "backup_destination_pending")
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		current, err = s.loadDestinationSecrets(ctx, "backup_destination")
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	access := normalized.AccessKey
	secret := normalized.SecretKey
	restic := normalized.ResticPassword
	if access == "" {
		access = current.AccessKey
	}
	if secret == "" {
		secret = current.SecretKey
	}
	if restic == "" {
		restic = current.ResticPassword
	}
	if access == "" || secret == "" || restic == "" {
		return ErrInvalid
	}
	accessCipher, err := secretbox.Seal(s.configKey, access)
	if err != nil {
		return ErrInvalid
	}
	secretCipher, err := secretbox.Seal(s.configKey, secret)
	if err != nil {
		return ErrInvalid
	}
	resticCipher, err := secretbox.Seal(s.configKey, restic)
	if err != nil {
		return ErrInvalid
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO backup_destination_pending (
			id, endpoint, bucket, prefix, region,
			access_key_ciphertext, secret_key_ciphertext, restic_password_ciphertext, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
		ON CONFLICT (id) DO UPDATE SET
			endpoint=EXCLUDED.endpoint,
			bucket=EXCLUDED.bucket,
			prefix=EXCLUDED.prefix,
			region=EXCLUDED.region,
			access_key_ciphertext=EXCLUDED.access_key_ciphertext,
			secret_key_ciphertext=EXCLUDED.secret_key_ciphertext,
			restic_password_ciphertext=EXCLUDED.restic_password_ciphertext,
			updated_at=now()
	`, destinationID, normalized.Endpoint, normalized.Bucket, normalized.Prefix, normalized.Region, accessCipher, secretCipher, resticCipher)
	return err
}

// PendingBackupSecrets returns the draft or confirmed secrets for a connection test.
func (s *Store) PendingBackupSecrets(ctx context.Context) (validate.DestinationInput, error) {
	item, err := s.loadDestinationSecrets(ctx, "backup_destination_pending")
	if errors.Is(err, pgx.ErrNoRows) {
		item, err = s.loadDestinationSecrets(ctx, "backup_destination")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return validate.DestinationInput{}, ErrNotFound
	}
	return item, err
}

// ConfirmBackupDestination promotes a draft after a successful connection test.
func (s *Store) ConfirmBackupDestination(ctx context.Context) (BackupDestination, error) {
	pending, err := s.loadDestinationSecrets(ctx, "backup_destination_pending")
	if errors.Is(err, pgx.ErrNoRows) {
		return BackupDestination{}, ErrNotFound
	}
	if err != nil {
		return BackupDestination{}, err
	}
	if s.configKey == "" {
		return BackupDestination{}, ErrInvalid
	}
	accessCipher, err := secretbox.Seal(s.configKey, pending.AccessKey)
	if err != nil {
		return BackupDestination{}, err
	}
	secretCipher, err := secretbox.Seal(s.configKey, pending.SecretKey)
	if err != nil {
		return BackupDestination{}, err
	}
	resticCipher, err := secretbox.Seal(s.configKey, pending.ResticPassword)
	if err != nil {
		return BackupDestination{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BackupDestination{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO backup_destination (
			id, endpoint, bucket, prefix, region,
			access_key_ciphertext, secret_key_ciphertext, restic_password_ciphertext, verified_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())
		ON CONFLICT (id) DO UPDATE SET
			endpoint=EXCLUDED.endpoint,
			bucket=EXCLUDED.bucket,
			prefix=EXCLUDED.prefix,
			region=EXCLUDED.region,
			access_key_ciphertext=EXCLUDED.access_key_ciphertext,
			secret_key_ciphertext=EXCLUDED.secret_key_ciphertext,
			restic_password_ciphertext=EXCLUDED.restic_password_ciphertext,
			verified_at=now(),
			updated_at=now()
	`, destinationID, pending.Endpoint, pending.Bucket, pending.Prefix, pending.Region, accessCipher, secretCipher, resticCipher); err != nil {
		return BackupDestination{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM backup_destination_pending WHERE id=$1`, destinationID); err != nil {
		return BackupDestination{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return BackupDestination{}, err
	}
	return s.GetBackupDestination(ctx)
}

// GetBackupSettings returns application backup settings or defaults.
func (s *Store) GetBackupSettings(ctx context.Context, appID string) (BackupSettings, error) {
	if !validID(appID) {
		return BackupSettings{}, ErrNotFound
	}
	item, err := s.loadBackupSettings(ctx, appID)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT exists(SELECT 1 FROM applications WHERE id=$1)`, appID).Scan(&exists); err != nil {
			return BackupSettings{}, err
		}
		if !exists {
			return BackupSettings{}, ErrNotFound
		}
		return defaultBackupSettings(), nil
	}
	return item, err
}

// SaveBackupSettings stores application backup settings.
func (s *Store) SaveBackupSettings(ctx context.Context, appID string, in validate.BackupSettingsInput) (BackupSettings, error) {
	if !validID(appID) {
		return BackupSettings{}, ErrNotFound
	}
	var runtime string
	err := s.pool.QueryRow(ctx, `SELECT runtime FROM applications WHERE id=$1`, appID).Scan(&runtime)
	if errors.Is(err, pgx.ErrNoRows) {
		return BackupSettings{}, ErrNotFound
	}
	if err != nil {
		return BackupSettings{}, err
	}
	normalized, err := validate.NormalizeBackupSettings(in, runtime)
	if err != nil {
		return BackupSettings{}, err
	}
	volumes, _, _, err := s.loadAppConfig(ctx, appID)
	if err != nil {
		return BackupSettings{}, err
	}
	for _, dir := range normalized.Directories {
		if matchBackupVolume(volumes, dir) == "" {
			return BackupSettings{}, validateError("ディレクトリは named Volume 上のパスで指定してください")
		}
	}
	if normalized.DatabaseEnabled && normalized.DatabaseMode == "cold" && matchBackupVolume(volumes, normalized.DatabaseDataPath) == "" {
		return BackupSettings{}, validateError("Database のデータディレクトリは named Volume 上のパスで指定してください")
	}
	if runtime == "compose" && normalized.DatabaseEnabled {
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return BackupSettings{}, err
		}
		defer tx.Rollback(ctx)
		composeRuntime, err := currentComposeRuntime(ctx, tx, appID)
		if err != nil {
			return BackupSettings{}, err
		}
		if _, ok := composeRuntime[normalized.DatabaseService]; !ok && len(composeRuntime) > 0 {
			return BackupSettings{}, validateError("Database のサービス名を確認してください")
		}
		_ = tx.Rollback(ctx)
	}
	dirs, _ := json.Marshal(normalized.Directories)
	args, _ := json.Marshal(normalized.CustomArgs)
	if normalized.CustomArgs == nil {
		args = []byte(`[]`)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO application_backup_settings (
			application_id, directories, directory_mode, database_enabled, database_service,
			database_kind, database_mode, database_data_path, custom_executable, custom_args,
			custom_output, custom_timeout_sec, stop_scope, updated_at
		) VALUES ($1, $2::jsonb, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11, $12, $13, now())
		ON CONFLICT (application_id) DO UPDATE SET
			directories=EXCLUDED.directories,
			directory_mode=EXCLUDED.directory_mode,
			database_enabled=EXCLUDED.database_enabled,
			database_service=EXCLUDED.database_service,
			database_kind=EXCLUDED.database_kind,
			database_mode=EXCLUDED.database_mode,
			database_data_path=EXCLUDED.database_data_path,
			custom_executable=EXCLUDED.custom_executable,
			custom_args=EXCLUDED.custom_args,
			custom_output=EXCLUDED.custom_output,
			custom_timeout_sec=EXCLUDED.custom_timeout_sec,
			stop_scope=EXCLUDED.stop_scope,
			updated_at=now()
	`, appID, string(dirs), normalized.DirectoryMode, normalized.DatabaseEnabled, normalized.DatabaseService,
		normalized.DatabaseKind, normalized.DatabaseMode, normalized.DatabaseDataPath, normalized.CustomExecutable,
		string(args), normalized.CustomOutput, normalized.CustomTimeoutSec, normalized.StopScope)
	if err != nil {
		return BackupSettings{}, err
	}
	return s.GetBackupSettings(ctx, appID)
}

// StartSystemBackup queues a local system backup.
func (s *Store) StartSystemBackup(ctx context.Context) (Job, error) {
	return s.startBackup(ctx, "system", "", false, "")
}

// StartApplicationBackup queues one application backup.
func (s *Store) StartApplicationBackup(ctx context.Context, appID string) (Job, error) {
	return s.startBackup(ctx, "application", appID, false, "")
}

// ListBackupSnapshots returns newest backup results.
func (s *Store) ListBackupSnapshots(ctx context.Context, appID string) ([]BackupSnapshot, error) {
	query := `
		SELECT id, job_id, kind, application_id, application_name, environment_id, mode, destination,
		       restic_snapshot_id, status, warnings, units, payload, error, started_at, finished_at
		FROM backup_snapshots
	`
	args := []any{}
	if appID != "" {
		if !validID(appID) {
			return nil, ErrNotFound
		}
		query += ` WHERE application_id=$1`
		args = append(args, appID)
	}
	query += ` ORDER BY started_at DESC LIMIT 100`
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BackupSnapshot{}
	for rows.Next() {
		item, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		item.Payload = nil
		out = append(out, item)
	}
	return out, rows.Err()
}

// PreviewRestore returns the confirmation view for a same-environment restore.
func (s *Store) PreviewRestore(ctx context.Context, appID string, in validate.RestoreInput) (RestorePreview, error) {
	app, snap, units, err := s.restoreSelection(ctx, appID, in)
	if err != nil {
		return RestorePreview{}, err
	}
	envName, err := s.environmentName(ctx, app.EnvironmentID)
	if err != nil {
		return RestorePreview{}, err
	}
	volumes := []string{}
	for _, unit := range units {
		if strings.HasPrefix(unit, "volume:") {
			volumes = append(volumes, strings.TrimPrefix(unit, "volume:"))
		}
	}
	database := ""
	for _, unit := range units {
		if unit == "database_logical" || unit == "database_cold" {
			database = unit
		}
	}
	restart := "復元前に停止中なら停止のまま、稼働中なら再起動します"
	return RestorePreview{
		EnvironmentID:   app.EnvironmentID,
		EnvironmentName: envName,
		ApplicationID:   app.ID,
		ApplicationName: app.Name,
		SnapshotID:      snap.ID,
		Units:           units,
		Overwrite:       units,
		Volumes:         volumes,
		Database:        database,
		RestartPolicy:   restart,
	}, nil
}

// StartRestore queues a pre-restore backup, then restore.
func (s *Store) StartRestore(ctx context.Context, appID string, in validate.RestoreInput) (Job, error) {
	if !in.Confirm {
		return Job{}, ErrInvalid
	}
	app, snap, units, err := s.restoreSelection(ctx, appID, in)
	if err != nil {
		return Job{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Job{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.reap(ctx, tx); err != nil {
		return Job{}, err
	}
	if err := lockSingleton(ctx, tx); err != nil {
		return Job{}, err
	}
	if err := rejectActiveJob(ctx, tx, app.ID); err != nil {
		return Job{}, err
	}
	if err := gateCapabilities(ctx, tx, app.EnvironmentID); err != nil {
		return Job{}, err
	}
	if _, err := s.confirmedSecrets(ctx); err != nil {
		return Job{}, err
	}
	restoreID := newID()
	preJobID := newID()
	preSnapID := newID()
	restoreJobID := newID()
	prePayload, err := json.Marshal(jobspec.Backup{
		Kind:          "application",
		ApplicationID: app.ID,
		SnapshotID:    preSnapID,
		Mode:          "hot",
		PreRestore:    true,
		RestoreJobID:  restoreJobID,
	})
	if err != nil {
		return Job{}, err
	}
	if err := insertJob(ctx, tx, preJobID, app.ID, app.EnvironmentID, nil, "backup", prePayload); err != nil {
		return Job{}, err
	}
	if err := insertSnapshot(ctx, tx, preSnapID, preJobID, "application", app, "hot", destinationLabel(snap.Destination)); err != nil {
		return Job{}, err
	}
	restorePayload, err := json.Marshal(jobspec.Restore{
		ApplicationID: app.ID,
		SnapshotID:    snap.ID,
		RestoreID:     restoreID,
		Units:         units,
	})
	if err != nil {
		return Job{}, err
	}
	if err := insertJob(ctx, tx, restoreJobID, app.ID, app.EnvironmentID, nil, "restore", restorePayload); err != nil {
		return Job{}, err
	}
	unitsJSON, _ := json.Marshal(units)
	if _, err := tx.Exec(ctx, `
		INSERT INTO restore_runs (
			id, job_id, application_id, snapshot_id, selected_units, pre_backup_snapshot_id,
			overwrite_units, restart_policy, phase
		) VALUES ($1, $2, $3, $4, $5::jsonb, $6, $5::jsonb, $7::jsonb, 'pre_backup')
	`, restoreID, restoreJobID, app.ID, snap.ID, string(unitsJSON), preSnapID, `{"restart_if_running":true}`); err != nil {
		return Job{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE jobs SET status='queued' WHERE id=$1`, restoreJobID); err != nil {
		return Job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Job{}, err
	}
	return s.getJob(ctx, restoreJobID)
}

// BackupConfig returns secrets for a running backup or restore job.
func (s *Store) BackupConfig(ctx context.Context, environmentID, jobID string) (BackupConfig, error) {
	if !validID(jobID) || !validID(environmentID) {
		return BackupConfig{}, ErrNotFound
	}
	var status, owner, jobType string
	var appID *string
	var payload []byte
	err := s.pool.QueryRow(ctx, `
		SELECT status, environment_id, type, application_id, payload FROM jobs WHERE id=$1
	`, jobID).Scan(&status, &owner, &jobType, &appID, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return BackupConfig{}, ErrNotFound
	}
	if err != nil {
		return BackupConfig{}, err
	}
	if owner != environmentID || status != "running" || (jobType != "backup" && jobType != "restore") {
		return BackupConfig{}, ErrNotFound
	}
	secrets, err := s.confirmedSecrets(ctx)
	if err != nil {
		return BackupConfig{}, err
	}
	cfg := BackupConfig{
		Endpoint:       secrets.Endpoint,
		Bucket:         secrets.Bucket,
		Prefix:         secrets.Prefix,
		Region:         secrets.Region,
		AccessKey:      secrets.AccessKey,
		SecretKey:      secrets.SecretKey,
		ResticPassword: secrets.ResticPassword,
		Settings:       defaultBackupSettings(),
		Volumes:        []Volume{},
	}
	if jobType == "backup" {
		var body jobspec.Backup
		if err := json.Unmarshal(payload, &body); err != nil {
			return BackupConfig{}, err
		}
		cfg.Kind = body.Kind
		cfg.Mode = body.Mode
		cfg.ApplicationID = body.ApplicationID
	} else {
		var body jobspec.Restore
		if err := json.Unmarshal(payload, &body); err != nil {
			return BackupConfig{}, err
		}
		cfg.Kind = "application"
		cfg.ApplicationID = body.ApplicationID
		cfg.Units = body.Units
		snap, err := s.getSnapshot(ctx, body.SnapshotID)
		if err != nil {
			return BackupConfig{}, err
		}
		cfg.Snapshot = &snap
		cfg.Mode = snap.Mode
	}
	if cfg.ApplicationID != "" {
		app, err := s.getApp(ctx, cfg.ApplicationID)
		if err != nil {
			return BackupConfig{}, err
		}
		cfg.Runtime = app.Runtime
		cfg.PublishedService = app.PublishedService
		cfg.ObservedStatus = app.ObservedStatus
		cfg.DesiredState = app.DesiredState
		name, err := id.ContainerName(app.ID)
		if err != nil {
			return BackupConfig{}, err
		}
		cfg.ContainerName = name
		settings, err := s.GetBackupSettings(ctx, app.ID)
		if err != nil {
			return BackupConfig{}, err
		}
		cfg.Settings = settings
		volumes, _, _, err := s.loadAppConfig(ctx, app.ID)
		if err != nil {
			return BackupConfig{}, err
		}
		cfg.Volumes = volumes
		cfg.CPULimit = app.CPULimit
		cfg.MemoryLimitMiB = app.MemoryLimitMiB
		_, env, _, err := s.loadAppConfig(ctx, app.ID)
		if err != nil {
			return BackupConfig{}, err
		}
		cfg.Env = env
		ciphers, err := s.loadSecretCiphers(ctx, app.ID)
		if err != nil {
			return BackupConfig{}, err
		}
		cfg.SecretCipher = ciphers
	}
	return cfg, nil
}

func (s *Store) loadSecretCiphers(ctx context.Context, appID string) ([]SecretCipher, error) {
	rows, err := s.pool.Query(ctx, `SELECT name, ciphertext FROM application_secrets WHERE application_id=$1 ORDER BY name`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SecretCipher{}
	for rows.Next() {
		var item SecretCipher
		if err := rows.Scan(&item.Name, &item.Ciphertext); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetProtectionStatus returns the stored protection visibility.
func (s *Store) GetProtectionStatus(ctx context.Context) (ProtectionStatus, error) {
	var item ProtectionStatus
	err := s.pool.QueryRow(ctx, `
		SELECT http_https, ssh, firewall, detail FROM protection_status WHERE id='default'
	`).Scan(&item.HTTPHTTPS, &item.SSH, &item.Firewall, &item.Detail)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProtectionStatus{HTTPHTTPS: "unknown", SSH: "unknown", Firewall: "unknown"}, nil
	}
	return item, err
}

// SaveProtectionStatus updates the visible protection state.
func (s *Store) SaveProtectionStatus(ctx context.Context, item ProtectionStatus) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO protection_status (id, http_https, ssh, firewall, detail, updated_at)
		VALUES ('default', $1, $2, $3, $4, now())
		ON CONFLICT (id) DO UPDATE SET
			http_https=EXCLUDED.http_https,
			ssh=EXCLUDED.ssh,
			firewall=EXCLUDED.firewall,
			detail=EXCLUDED.detail,
			updated_at=now()
	`, item.HTTPHTTPS, item.SSH, item.Firewall, item.Detail)
	return err
}

// ScheduleDueBackups queues daily backups at 03:00 UTC.
func (s *Store) ScheduleDueBackups(ctx context.Context, now time.Time) error {
	now = now.UTC()
	if now.Hour() != 3 {
		return nil
	}
	dest, err := s.GetBackupDestination(ctx)
	if err != nil || !dest.Configured {
		return err
	}
	var last *time.Time
	_ = s.pool.QueryRow(ctx, `SELECT last_scheduled_on FROM backup_destination WHERE id=$1`, destinationID).Scan(&last)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if last != nil && !last.Before(today) {
		return nil
	}
	retry := false
	if _, err := s.StartSystemBackup(ctx); err != nil {
		if errors.Is(err, ErrJobActive) || errors.Is(err, ErrAgentOffline) || errors.Is(err, ErrModeMismatch) {
			retry = true
		} else {
			return err
		}
	}
	rows, err := s.pool.Query(ctx, `SELECT application_id FROM application_backup_settings`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var appID string
		if err := rows.Scan(&appID); err != nil {
			return err
		}
		if _, err := s.StartApplicationBackup(ctx, appID); err != nil {
			if errors.Is(err, ErrJobActive) || errors.Is(err, ErrAgentOffline) || errors.Is(err, ErrModeMismatch) {
				retry = true
				continue
			}
			if !errors.Is(err, ErrNotFound) {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if retry {
		return nil
	}
	_, err = s.pool.Exec(ctx, `UPDATE backup_destination SET last_scheduled_on=$2 WHERE id=$1`, destinationID, today)
	return err
}

func (s *Store) startBackup(ctx context.Context, kind, appID string, preRestore bool, restoreJobID string) (Job, error) {
	if _, err := s.confirmedSecrets(ctx); err != nil {
		return Job{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Job{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.reap(ctx, tx); err != nil {
		return Job{}, err
	}
	if err := lockSingleton(ctx, tx); err != nil {
		return Job{}, err
	}
	envID, envName, app, mode, err := s.backupTarget(ctx, tx, kind, appID)
	if err != nil {
		return Job{}, err
	}
	if err := gateCapabilities(ctx, tx, envID); err != nil {
		return Job{}, err
	}
	if kind == "application" {
		if err := rejectActiveJob(ctx, tx, app.ID); err != nil {
			return Job{}, err
		}
	} else if err := rejectSystemBackup(ctx, tx, envID); err != nil {
		return Job{}, err
	}
	jobID := newID()
	snapID := newID()
	payload, err := json.Marshal(jobspec.Backup{
		Kind:          kind,
		ApplicationID: app.ID,
		SnapshotID:    snapID,
		Mode:          mode,
		PreRestore:    preRestore,
		RestoreJobID:  restoreJobID,
	})
	if err != nil {
		return Job{}, err
	}
	if err := insertJob(ctx, tx, jobID, app.ID, envID, nil, "backup", payload); err != nil {
		return Job{}, err
	}
	dest, _ := s.GetBackupDestination(ctx)
	if err := insertSnapshot(ctx, tx, snapID, jobID, kind, app, mode, dest.Bucket+"/"+dest.Prefix); err != nil {
		return Job{}, err
	}
	_ = envName
	if err := tx.Commit(ctx); err != nil {
		return Job{}, err
	}
	return s.getJob(ctx, jobID)
}

func (s *Store) backupTarget(ctx context.Context, tx pgx.Tx, kind, appID string) (string, string, Application, string, error) {
	if kind == "system" {
		var envID, envName string
		err := tx.QueryRow(ctx, `SELECT id, name FROM docker_environments WHERE name='local'`).Scan(&envID, &envName)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", Application{}, "", ErrNotFound
		}
		return envID, envName, Application{Name: "system", EnvironmentID: envID}, "hot", err
	}
	if !validID(appID) {
		return "", "", Application{}, "", ErrNotFound
	}
	app, err := s.getAppTx(ctx, tx, appID)
	if err != nil {
		return "", "", Application{}, "", err
	}
	settings, err := s.loadBackupSettingsTx(ctx, tx, appID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", "", Application{}, "", err
	}
	mode := "hot"
	if settings.DirectoryMode == "cold" || (settings.DatabaseEnabled && settings.DatabaseMode == "cold") {
		mode = "cold"
	}
	envName, err := environmentNameTx(ctx, tx, app.EnvironmentID)
	return app.EnvironmentID, envName, app, mode, err
}

func (s *Store) finishBackup(ctx context.Context, tx pgx.Tx, jobID string, payload []byte, res JobResult) error {
	var body jobspec.Backup
	if err := json.Unmarshal(payload, &body); err != nil {
		return err
	}
	warnings, _ := json.Marshal(res.Warnings)
	if res.Warnings == nil {
		warnings = []byte(`[]`)
	}
	units, _ := json.Marshal(res.Units)
	if res.Units == nil {
		units = []byte(`[]`)
	}
	snapPayload := res.SnapshotPayload
	if len(snapPayload) == 0 {
		snapPayload = []byte(`{}`)
	}
	status := res.Status
	if _, err := tx.Exec(ctx, `
		UPDATE backup_snapshots
		SET status=$2, restic_snapshot_id=$3, warnings=$4::jsonb, units=$5::jsonb, payload=$6::jsonb,
		    error=$7, finished_at=now()
		WHERE id=$1
	`, body.SnapshotID, status, res.ResticSnapshotID, string(warnings), string(units), string(snapPayload), res.Error); err != nil {
		return err
	}
	if body.PreRestore {
		if status != "succeeded" {
			_, err := tx.Exec(ctx, `
				UPDATE restore_runs SET phase='failed', error=$2, finished_at=now()
				WHERE pre_backup_snapshot_id=$1 AND phase='pre_backup'
			`, body.SnapshotID, "復元前バックアップに失敗したため Restore を開始しませんでした")
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				UPDATE jobs SET status='failed', error=$2, finished_at=now()
				WHERE id=$1 AND status='queued'
			`, body.RestoreJobID, "復元前バックアップに失敗したため Restore を開始しませんでした")
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE restore_runs SET phase='restoring' WHERE pre_backup_snapshot_id=$1 AND phase='pre_backup'
		`, body.SnapshotID)
		return err
	}
	return nil
}

func (s *Store) finishRestore(ctx context.Context, tx pgx.Tx, jobID, appID string, payload []byte, res JobResult) error {
	var body jobspec.Restore
	if err := json.Unmarshal(payload, &body); err != nil {
		return err
	}
	phase := "failed"
	if res.Status == "succeeded" {
		phase = "succeeded"
	}
	if res.Status == "succeeded" && len(res.Units) > 0 && len(res.Units) != len(body.Units) {
		phase = "failed"
		res.Status = "failed"
		if res.Error == "" {
			res.Error = "Restore は選択した項目をすべて戻せなかったため失敗にしました"
		}
		if _, err := tx.Exec(ctx, `UPDATE jobs SET status='failed', error=$2 WHERE id=$1`, jobID, res.Error); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE restore_runs SET phase=$2, error=$3, finished_at=now() WHERE id=$1
	`, body.RestoreID, phase, res.Error); err != nil {
		return err
	}
	if phase != "succeeded" {
		if res.ObservedStatus != "" {
			_, err := tx.Exec(ctx, `
				UPDATE applications SET observed_status=$2, observed_at=now(), updated_at=now() WHERE id=$1
			`, appID, res.ObservedStatus)
			return err
		}
		return nil
	}
	if containsUnit(body.Units, "settings") || containsUnit(body.Units, "env") || containsUnit(body.Units, "secrets") {
		if err := s.applyRestoredSettings(ctx, tx, appID, body.SnapshotID, body.Units); err != nil {
			_, _ = tx.Exec(ctx, `UPDATE restore_runs SET phase='failed', error=$2, finished_at=now() WHERE id=$1`, body.RestoreID, err.Error())
			_, _ = tx.Exec(ctx, `UPDATE jobs SET status='failed', error=$2 WHERE id=$1`, jobID, err.Error())
			return nil
		}
	}
	if res.ObservedStatus != "" {
		_, err := tx.Exec(ctx, `
			UPDATE applications SET observed_status=$2, container_id=$3, observed_at=now(), updated_at=now() WHERE id=$1
		`, appID, res.ObservedStatus, res.ContainerID)
		return err
	}
	return nil
}

func (s *Store) applyRestoredSettings(ctx context.Context, tx pgx.Tx, appID, snapshotID string, units []string) error {
	snap, err := scanSnapshot(tx.QueryRow(ctx, `
		SELECT id, job_id, kind, application_id, application_name, environment_id, mode, destination,
		       restic_snapshot_id, status, warnings, units, payload, error, started_at, finished_at
		FROM backup_snapshots WHERE id=$1
	`, snapshotID))
	if err != nil {
		return err
	}
	var payload struct {
		CPULimit       string            `json:"cpu_limit"`
		MemoryLimitMiB *int              `json:"memory_limit_mib"`
		Env            []validate.EnvVar `json:"env"`
		Secrets        []struct {
			Name       string `json:"name"`
			Ciphertext string `json:"ciphertext"`
		} `json:"secrets"`
	}
	if err := json.Unmarshal(snap.Payload, &payload); err != nil {
		return err
	}
	if containsUnit(units, "secrets") {
		for _, item := range payload.Secrets {
			if _, err := secretbox.Open(s.configKey, item.Ciphertext); err != nil {
				return errors.New("Secret 暗号化鍵が異なるため Secret を復元できませんでした")
			}
		}
	}
	if containsUnit(units, "settings") {
		if _, err := tx.Exec(ctx, `UPDATE applications SET cpu_limit=$2, memory_limit_mib=$3, updated_at=now() WHERE id=$1`, appID, payload.CPULimit, payload.MemoryLimitMiB); err != nil {
			return err
		}
	}
	if containsUnit(units, "env") {
		if _, err := tx.Exec(ctx, `DELETE FROM application_env WHERE application_id=$1`, appID); err != nil {
			return err
		}
		for _, item := range payload.Env {
			if _, err := tx.Exec(ctx, `INSERT INTO application_env (application_id, name, value) VALUES ($1, $2, $3)`, appID, item.Name, item.Value); err != nil {
				return err
			}
		}
	}
	if containsUnit(units, "secrets") {
		if _, err := tx.Exec(ctx, `DELETE FROM application_secrets WHERE application_id=$1`, appID); err != nil {
			return err
		}
		for _, item := range payload.Secrets {
			if _, err := tx.Exec(ctx, `INSERT INTO application_secrets (application_id, name, ciphertext) VALUES ($1, $2, $3)`, appID, item.Name, item.Ciphertext); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) restoreSelection(ctx context.Context, appID string, in validate.RestoreInput) (Application, BackupSnapshot, []string, error) {
	if !validID(appID) || !validID(in.SnapshotID) {
		return Application{}, BackupSnapshot{}, nil, ErrNotFound
	}
	app, err := s.getApp(ctx, appID)
	if err != nil {
		return Application{}, BackupSnapshot{}, nil, err
	}
	snap, err := s.getSnapshot(ctx, in.SnapshotID)
	if err != nil {
		return Application{}, BackupSnapshot{}, nil, err
	}
	if snap.ApplicationID != app.ID || snap.Status != "succeeded" {
		return Application{}, BackupSnapshot{}, nil, ErrInvalid
	}
	if snap.EnvironmentID != "" && snap.EnvironmentID != app.EnvironmentID {
		return Application{}, BackupSnapshot{}, nil, ErrInvalid
	}
	if len(in.Units) == 0 {
		return Application{}, BackupSnapshot{}, nil, ErrInvalid
	}
	available := map[string]bool{}
	for _, unit := range snap.Units {
		available[unit] = true
	}
	units := []string{}
	for _, unit := range in.Units {
		if !available[unit] {
			return Application{}, BackupSnapshot{}, nil, ErrInvalid
		}
		units = append(units, unit)
	}
	return app, snap, units, nil
}

func (s *Store) confirmedSecrets(ctx context.Context) (validate.DestinationInput, error) {
	item, err := s.loadDestinationSecrets(ctx, "backup_destination")
	if errors.Is(err, pgx.ErrNoRows) {
		return validate.DestinationInput{}, ErrBackupNotReady
	}
	return item, err
}

func (s *Store) loadDestinationSecrets(ctx context.Context, table string) (validate.DestinationInput, error) {
	var item validate.DestinationInput
	var accessCipher, secretCipher, resticCipher string
	query := `SELECT endpoint, bucket, prefix, region, access_key_ciphertext, secret_key_ciphertext, restic_password_ciphertext FROM ` + table + ` WHERE id=$1`
	err := s.pool.QueryRow(ctx, query, destinationID).Scan(&item.Endpoint, &item.Bucket, &item.Prefix, &item.Region, &accessCipher, &secretCipher, &resticCipher)
	if err != nil {
		return validate.DestinationInput{}, err
	}
	item.AccessKey, err = secretbox.Open(s.configKey, accessCipher)
	if err != nil {
		return validate.DestinationInput{}, err
	}
	item.SecretKey, err = secretbox.Open(s.configKey, secretCipher)
	if err != nil {
		return validate.DestinationInput{}, err
	}
	item.ResticPassword, err = secretbox.Open(s.configKey, resticCipher)
	return item, err
}

func (s *Store) loadBackupSettings(ctx context.Context, appID string) (BackupSettings, error) {
	return scanBackupSettings(s.pool.QueryRow(ctx, `
		SELECT directories, directory_mode, database_enabled, database_service, database_kind, database_mode,
		       database_data_path, custom_executable, custom_args, custom_output, custom_timeout_sec, stop_scope
		FROM application_backup_settings WHERE application_id=$1
	`, appID))
}

func (s *Store) loadBackupSettingsTx(ctx context.Context, tx pgx.Tx, appID string) (BackupSettings, error) {
	return scanBackupSettings(tx.QueryRow(ctx, `
		SELECT directories, directory_mode, database_enabled, database_service, database_kind, database_mode,
		       database_data_path, custom_executable, custom_args, custom_output, custom_timeout_sec, stop_scope
		FROM application_backup_settings WHERE application_id=$1
	`, appID))
}

func (s *Store) getSnapshot(ctx context.Context, id string) (BackupSnapshot, error) {
	item, err := scanSnapshot(s.pool.QueryRow(ctx, `
		SELECT id, job_id, kind, application_id, application_name, environment_id, mode, destination,
		       restic_snapshot_id, status, warnings, units, payload, error, started_at, finished_at
		FROM backup_snapshots WHERE id=$1
	`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return BackupSnapshot{}, ErrNotFound
	}
	return item, err
}

func (s *Store) environmentName(ctx context.Context, id string) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `SELECT name FROM docker_environments WHERE id=$1`, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

func (s *Store) getAppTx(ctx context.Context, tx pgx.Tx, appID string) (Application, error) {
	app, err := scanApplication(tx.QueryRow(ctx, applicationSelect+` WHERE id=$1 FOR UPDATE`, appID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, ErrNotFound
	}
	return app, err
}

func defaultBackupSettings() BackupSettings {
	return BackupSettings{
		Directories:   []string{},
		DirectoryMode: "hot",
		DatabaseMode:  "hot",
		CustomArgs:    []string{},
		StopScope:     "application",
	}
}

func insertSnapshot(ctx context.Context, tx pgx.Tx, snapID, jobID, kind string, app Application, mode, destination string) error {
	var appID any
	if app.ID != "" {
		appID = app.ID
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO backup_snapshots (
			id, job_id, kind, application_id, application_name, environment_id, mode, destination, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'failed')
	`, snapID, jobID, kind, appID, app.Name, nullIfEmpty(app.EnvironmentID), mode, destination)
	return err
}

func rejectSystemBackup(ctx context.Context, tx pgx.Tx, environmentID string) error {
	var active bool
	err := tx.QueryRow(ctx, `
		SELECT exists(
			SELECT 1 FROM jobs
			WHERE environment_id=$1 AND type='backup' AND application_id IS NULL AND status IN ('queued', 'running')
		)
	`, environmentID).Scan(&active)
	if err != nil {
		return err
	}
	if active {
		return ErrJobActive
	}
	return nil
}

func scanBackupSettings(row pgx.Row) (BackupSettings, error) {
	var item BackupSettings
	var dirs, args []byte
	err := row.Scan(&dirs, &item.DirectoryMode, &item.DatabaseEnabled, &item.DatabaseService, &item.DatabaseKind, &item.DatabaseMode,
		&item.DatabaseDataPath, &item.CustomExecutable, &args, &item.CustomOutput, &item.CustomTimeoutSec, &item.StopScope)
	if err != nil {
		return BackupSettings{}, err
	}
	_ = json.Unmarshal(dirs, &item.Directories)
	_ = json.Unmarshal(args, &item.CustomArgs)
	if item.Directories == nil {
		item.Directories = []string{}
	}
	if item.CustomArgs == nil {
		item.CustomArgs = []string{}
	}
	return item, nil
}

func scanSnapshot(row pgx.Row) (BackupSnapshot, error) {
	var item BackupSnapshot
	var jobID, appID, envID *string
	var warnings, units, payload []byte
	err := row.Scan(&item.ID, &jobID, &item.Kind, &appID, &item.ApplicationName, &envID, &item.Mode, &item.Destination,
		&item.ResticSnapshotID, &item.Status, &warnings, &units, &payload, &item.Error, &item.StartedAt, &item.FinishedAt)
	if err != nil {
		return BackupSnapshot{}, err
	}
	if jobID != nil {
		item.JobID = *jobID
	}
	if appID != nil {
		item.ApplicationID = *appID
	}
	if envID != nil {
		item.EnvironmentID = *envID
	}
	_ = json.Unmarshal(warnings, &item.Warnings)
	_ = json.Unmarshal(units, &item.Units)
	item.Payload = payload
	if item.Warnings == nil {
		item.Warnings = []string{}
	}
	if item.Units == nil {
		item.Units = []string{}
	}
	return item, nil
}

func containsUnit(units []string, want string) bool {
	for _, unit := range units {
		if unit == want {
			return true
		}
	}
	return false
}

func destinationLabel(value string) string {
	return value
}

func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func validateError(message string) error {
	return &validate.Error{Code: "invalid", Message: message}
}

func matchBackupVolume(volumes []Volume, path string) string {
	for _, vol := range volumes {
		if vol.Path == path || strings.HasPrefix(path, strings.TrimRight(vol.Path, "/")+"/") {
			return vol.DockerName
		}
	}
	return ""
}

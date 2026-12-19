package store

import (
	"context"
	"encoding/json"
	"errors"

	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
	"docker-paas/internal/secretbox"
	"docker-paas/internal/validate"

	"github.com/jackc/pgx/v5"
)

type pendingConfig struct {
	CPULimit       string                 `json:"cpu_limit"`
	MemoryLimitMiB *int                   `json:"memory_limit_mib"`
	Volumes        []validate.VolumeMount `json:"volumes"`
	Env            []validate.EnvVar      `json:"env"`
	Secrets        []pendingSecret        `json:"secrets"`
}

type pendingSecret struct {
	Name       string `json:"name"`
	Ciphertext string `json:"ciphertext"`
}

// UpdateConfig saves limits, volumes, env, and secrets. A running app queues configure.
func (s *Store) UpdateConfig(ctx context.Context, appID string, in validate.ConfigInput) (ConfigChange, error) {
	if !validID(appID) {
		return ConfigChange{}, ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ConfigChange{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.reap(ctx, tx); err != nil {
		return ConfigChange{}, err
	}
	if err := lockSingleton(ctx, tx); err != nil {
		return ConfigChange{}, err
	}
	var envID, observed, imageRef, runtime, published, envName string
	var hostPort, containerPort int
	err = tx.QueryRow(ctx, `
		SELECT a.environment_id, a.observed_status, a.image_ref, a.runtime, a.published_service,
		       a.host_port, a.container_port, e.name
		FROM applications a
		JOIN docker_environments e ON e.id = a.environment_id
		WHERE a.id=$1
		FOR UPDATE OF a
	`, appID).Scan(&envID, &observed, &imageRef, &runtime, &published, &hostPort, &containerPort, &envName)
	if errors.Is(err, pgx.ErrNoRows) {
		return ConfigChange{}, ErrNotFound
	}
	if err != nil {
		return ConfigChange{}, err
	}
	normalized, err := validate.NormalizeConfig(in, runtime)
	if err != nil {
		return ConfigChange{}, err
	}
	if runtime == "compose" {
		composeRuntime, err := currentComposeRuntime(ctx, tx, appID)
		if err != nil {
			return ConfigChange{}, err
		}
		services := make(map[string]struct{}, len(composeRuntime))
		for name := range composeRuntime {
			services[name] = struct{}{}
		}
		if err := validate.RequireVolumeServices(normalized.Volumes, services); err != nil {
			return ConfigChange{}, err
		}
	}
	if err := rejectActiveJob(ctx, tx, appID); err != nil {
		return ConfigChange{}, err
	}
	if observed == "running" && imageRef != "" {
		if err := gateCapabilities(ctx, tx, envID); err != nil {
			return ConfigChange{}, err
		}
		pending, err := s.buildPending(ctx, tx, appID, normalized)
		if err != nil {
			return ConfigChange{}, err
		}
		raw, err := json.Marshal(pending)
		if err != nil {
			return ConfigChange{}, err
		}
		name, err := id.ContainerName(appID)
		if err != nil {
			return ConfigChange{}, err
		}
		hostnames, err := listHostnamesTx(ctx, tx, appID)
		if err != nil {
			return ConfigChange{}, err
		}
		network, resolver := s.placementNetwork(envName)
		imageRefs, err := currentImageRefs(ctx, tx, appID)
		if err != nil {
			return ConfigChange{}, err
		}
		composeRuntime, err := currentComposeRuntime(ctx, tx, appID)
		if err != nil {
			return ConfigChange{}, err
		}
		volumeNames := make([]string, 0, len(normalized.Volumes))
		for _, item := range normalized.Volumes {
			volumeNames = append(volumeNames, item.Name)
		}
		envNames := make([]string, 0, len(normalized.Env))
		for _, item := range normalized.Env {
			envNames = append(envNames, item.Name)
		}
		secretNames := make([]string, 0, len(normalized.Secrets))
		for _, item := range normalized.Secrets {
			secretNames = append(secretNames, item.Name)
		}
		payload, err := json.Marshal(jobspec.Configure{
			ApplicationID:    appID,
			ImageRef:         imageRef,
			HostPort:         hostPort,
			ContainerPort:    containerPort,
			ContainerName:    name,
			Network:          network,
			Hostnames:        hostnames,
			CertResolver:     resolver,
			Runtime:          runtime,
			PublishedService: published,
			ImageRefs:        imageRefs,
			ComposeRuntime:   composeRuntime,
			CPULimit:         normalized.CPULimit,
			MemoryLimitMiB:   normalized.MemoryLimitMiB,
			Volumes:          volumeNames,
			EnvNames:         envNames,
			SecretNames:      secretNames,
		})
		if err != nil {
			return ConfigChange{}, err
		}
		jobID := newID()
		if err := insertJob(ctx, tx, jobID, appID, envID, nil, "configure", payload); err != nil {
			return ConfigChange{}, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO application_config_pending (application_id, job_id, payload)
			VALUES ($1, $2, $3::jsonb)
		`, appID, jobID, string(raw)); err != nil {
			return ConfigChange{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ConfigChange{}, err
		}
		job, err := s.getJob(ctx, jobID)
		if err != nil {
			return ConfigChange{}, err
		}
		view, err := s.configView(ctx, appID)
		if err != nil {
			return ConfigChange{}, err
		}
		return ConfigChange{Config: view, Job: &job}, nil
	}
	if err := s.replaceAppConfig(ctx, tx, appID, envID, runtime, normalized, true); err != nil {
		return ConfigChange{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ConfigChange{}, err
	}
	view, err := s.configView(ctx, appID)
	if err != nil {
		return ConfigChange{}, err
	}
	return ConfigChange{Config: view}, nil
}

// ListVolumes returns remaining named volumes, including leftovers after app delete.
func (s *Store) ListVolumes(ctx context.Context) ([]Volume, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, application_id, environment_id, name, mount_path, service, docker_name
		FROM application_volumes
		ORDER BY created_at, name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Volume{}
	for rows.Next() {
		item, err := scanVolume(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// DeleteVolume queues removal of one named volume.
func (s *Store) DeleteVolume(ctx context.Context, volumeID string) (Job, Volume, error) {
	if !validID(volumeID) {
		return Job{}, Volume{}, ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Job{}, Volume{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.reap(ctx, tx); err != nil {
		return Job{}, Volume{}, err
	}
	if err := lockSingleton(ctx, tx); err != nil {
		return Job{}, Volume{}, err
	}
	vol, err := scanVolume(tx.QueryRow(ctx, `
		SELECT id, application_id, environment_id, name, mount_path, service, docker_name
		FROM application_volumes WHERE id=$1 FOR UPDATE
	`, volumeID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, Volume{}, ErrNotFound
	}
	if err != nil {
		return Job{}, Volume{}, err
	}
	if vol.ApplicationID != nil {
		var desired, observed string
		err = tx.QueryRow(ctx, `SELECT desired_state, observed_status FROM applications WHERE id=$1 FOR UPDATE`, *vol.ApplicationID).
			Scan(&desired, &observed)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Job{}, Volume{}, err
		}
		if err == nil && (desired != "stopped" || observed == "running") {
			return Job{}, Volume{}, ErrNotStopped
		}
		if err := rejectActiveJob(ctx, tx, *vol.ApplicationID); err != nil {
			return Job{}, Volume{}, err
		}
	} else if err := rejectVolumeJob(ctx, tx, vol.EnvironmentID, vol.ID); err != nil {
		return Job{}, Volume{}, err
	}
	if err := gateCapabilities(ctx, tx, vol.EnvironmentID); err != nil {
		return Job{}, Volume{}, err
	}
	appID := ""
	if vol.ApplicationID != nil {
		appID = *vol.ApplicationID
	}
	payload, err := json.Marshal(jobspec.VolumeDelete{
		VolumeID:      vol.ID,
		DockerName:    vol.DockerName,
		ApplicationID: appID,
		EnvironmentID: vol.EnvironmentID,
	})
	if err != nil {
		return Job{}, Volume{}, err
	}
	jobID := newID()
	if err := insertJob(ctx, tx, jobID, appID, vol.EnvironmentID, nil, "volume_delete", payload); err != nil {
		return Job{}, Volume{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Job{}, Volume{}, err
	}
	job, err := s.getJob(ctx, jobID)
	return job, vol, err
}

// RuntimeConfig returns the settings a running job may use.
func (s *Store) RuntimeConfig(ctx context.Context, environmentID, jobID string) (RuntimeConfig, error) {
	if !validID(jobID) || !validID(environmentID) {
		return RuntimeConfig{}, ErrNotFound
	}
	var status, owner, jobType string
	var appID *string
	err := s.pool.QueryRow(ctx, `
		SELECT status, environment_id, type, application_id FROM jobs WHERE id=$1
	`, jobID).Scan(&status, &owner, &jobType, &appID)
	if errors.Is(err, pgx.ErrNoRows) {
		return RuntimeConfig{}, ErrNotFound
	}
	if err != nil {
		return RuntimeConfig{}, err
	}
	if owner != environmentID || status != "running" || appID == nil {
		return RuntimeConfig{}, ErrNotFound
	}
	switch jobType {
	case "deploy", "rollback", "publish", "configure":
	default:
		return RuntimeConfig{}, ErrNotFound
	}
	if jobType == "configure" {
		var raw []byte
		err := s.pool.QueryRow(ctx, `SELECT payload FROM application_config_pending WHERE application_id=$1 AND job_id=$2`, *appID, jobID).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return RuntimeConfig{}, ErrNotFound
		}
		if err != nil {
			return RuntimeConfig{}, err
		}
		var pending pendingConfig
		if err := json.Unmarshal(raw, &pending); err != nil {
			return RuntimeConfig{}, err
		}
		return s.runtimeFromPending(pending)
	}
	return s.confirmedRuntime(ctx, *appID)
}

// ListAuditLogs returns the newest administrator changes.
func (s *Store) ListAuditLogs(ctx context.Context) ([]AuditLog, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, created_at, action, target_type, target_id, target_name, result
		FROM audit_logs
		ORDER BY created_at DESC
		LIMIT 100
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditLog{}
	for rows.Next() {
		var item AuditLog
		if err := rows.Scan(&item.ID, &item.CreatedAt, &item.Action, &item.TargetType, &item.TargetID, &item.TargetName, &item.Result); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// RecordAudit stores one administrator change. Secret values are not accepted.
func (s *Store) RecordAudit(ctx context.Context, action, targetType, targetID, targetName, result string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO audit_logs (id, action, target_type, target_id, target_name, result)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, newID(), action, targetType, targetID, targetName, result)
	return err
}

func (s *Store) replaceAppConfig(ctx context.Context, tx pgx.Tx, appID, envID, runtime string, in validate.ConfigInput, keepSecrets bool) error {
	if _, err := tx.Exec(ctx, `UPDATE applications SET cpu_limit=$2, memory_limit_mib=$3, updated_at=now() WHERE id=$1`, appID, in.CPULimit, in.MemoryLimitMiB); err != nil {
		return err
	}
	if err := s.replaceVolumes(ctx, tx, appID, envID, in.Volumes); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM application_env WHERE application_id=$1`, appID); err != nil {
		return err
	}
	for _, item := range in.Env {
		if _, err := tx.Exec(ctx, `INSERT INTO application_env (application_id, name, value) VALUES ($1, $2, $3)`, appID, item.Name, item.Value); err != nil {
			return err
		}
	}
	return s.replaceSecrets(ctx, tx, appID, in.Secrets, keepSecrets)
}

func (s *Store) replaceVolumes(ctx context.Context, tx pgx.Tx, appID, envID string, volumes []validate.VolumeMount) error {
	keep := map[string]bool{}
	for _, item := range volumes {
		dockerName, err := id.VolumeDockerName(appID, item.Name)
		if err != nil {
			return err
		}
		keep[item.Name] = true
		var existing string
		err = tx.QueryRow(ctx, `SELECT id FROM application_volumes WHERE docker_name=$1`, dockerName).Scan(&existing)
		if errors.Is(err, pgx.ErrNoRows) {
			if _, err := tx.Exec(ctx, `
				INSERT INTO application_volumes (id, application_id, environment_id, name, mount_path, service, docker_name)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
			`, newID(), appID, envID, item.Name, item.Path, item.Service, dockerName); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE application_volumes
			SET application_id=$2, mount_path=$3, service=$4, name=$5
			WHERE id=$1
		`, existing, appID, item.Path, item.Service, item.Name); err != nil {
			return err
		}
	}
	rows, err := tx.Query(ctx, `SELECT id, name FROM application_volumes WHERE application_id=$1`, appID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var detach []string
	for rows.Next() {
		var vid, name string
		if err := rows.Scan(&vid, &name); err != nil {
			return err
		}
		if !keep[name] {
			detach = append(detach, vid)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, vid := range detach {
		if _, err := tx.Exec(ctx, `UPDATE application_volumes SET application_id=NULL WHERE id=$1`, vid); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) replaceSecrets(ctx context.Context, tx pgx.Tx, appID string, secrets []validate.SecretInput, keepEmpty bool) error {
	current := map[string]string{}
	rows, err := tx.Query(ctx, `SELECT name, ciphertext FROM application_secrets WHERE application_id=$1`, appID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var name, cipher string
		if err := rows.Scan(&name, &cipher); err != nil {
			rows.Close()
			return err
		}
		current[name] = cipher
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM application_secrets WHERE application_id=$1`, appID); err != nil {
		return err
	}
	for _, item := range secrets {
		cipher := ""
		if item.Value == "" && keepEmpty {
			cipher = current[item.Name]
		}
		if cipher == "" {
			if s.configKey == "" {
				return ErrInvalid
			}
			sealed, err := secretbox.Seal(s.configKey, item.Value)
			if err != nil {
				return ErrInvalid
			}
			cipher = sealed
		}
		if _, err := tx.Exec(ctx, `INSERT INTO application_secrets (application_id, name, ciphertext) VALUES ($1, $2, $3)`, appID, item.Name, cipher); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) buildPending(ctx context.Context, tx pgx.Tx, appID string, in validate.ConfigInput) (pendingConfig, error) {
	out := pendingConfig{CPULimit: in.CPULimit, MemoryLimitMiB: in.MemoryLimitMiB, Volumes: in.Volumes, Env: in.Env}
	if out.Volumes == nil {
		out.Volumes = []validate.VolumeMount{}
	}
	if out.Env == nil {
		out.Env = []validate.EnvVar{}
	}
	current := map[string]string{}
	rows, err := tx.Query(ctx, `SELECT name, ciphertext FROM application_secrets WHERE application_id=$1`, appID)
	if err != nil {
		return pendingConfig{}, err
	}
	for rows.Next() {
		var name, cipher string
		if err := rows.Scan(&name, &cipher); err != nil {
			rows.Close()
			return pendingConfig{}, err
		}
		current[name] = cipher
	}
	rows.Close()
	for _, item := range in.Secrets {
		cipher := current[item.Name]
		if item.Value != "" || cipher == "" {
			if s.configKey == "" {
				return pendingConfig{}, ErrInvalid
			}
			sealed, err := secretbox.Seal(s.configKey, item.Value)
			if err != nil {
				return pendingConfig{}, ErrInvalid
			}
			cipher = sealed
		}
		out.Secrets = append(out.Secrets, pendingSecret{Name: item.Name, Ciphertext: cipher})
	}
	if out.Secrets == nil {
		out.Secrets = []pendingSecret{}
	}
	return out, nil
}

func (s *Store) applyPendingConfig(ctx context.Context, tx pgx.Tx, appID, jobID string) error {
	var raw []byte
	var envID, runtime string
	err := tx.QueryRow(ctx, `
		SELECT p.payload, a.environment_id, a.runtime
		FROM application_config_pending p
		JOIN applications a ON a.id = p.application_id
		WHERE p.application_id=$1 AND p.job_id=$2
	`, appID, jobID).Scan(&raw, &envID, &runtime)
	if err != nil {
		return err
	}
	var pending pendingConfig
	if err := json.Unmarshal(raw, &pending); err != nil {
		return err
	}
	secrets := make([]validate.SecretInput, 0, len(pending.Secrets))
	for _, item := range pending.Secrets {
		plain, err := secretbox.Open(s.configKey, item.Ciphertext)
		if err != nil {
			return err
		}
		secrets = append(secrets, validate.SecretInput{Name: item.Name, Value: plain})
	}
	if err := s.replaceAppConfig(ctx, tx, appID, envID, runtime, validate.ConfigInput{
		CPULimit:       pending.CPULimit,
		MemoryLimitMiB: pending.MemoryLimitMiB,
		Volumes:        pending.Volumes,
		Env:            pending.Env,
		Secrets:        secrets,
	}, false); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM application_config_pending WHERE application_id=$1`, appID)
	return err
}

func (s *Store) confirmedRuntime(ctx context.Context, appID string) (RuntimeConfig, error) {
	var cpu string
	var mem *int
	if err := s.pool.QueryRow(ctx, `SELECT cpu_limit, memory_limit_mib FROM applications WHERE id=$1`, appID).Scan(&cpu, &mem); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RuntimeConfig{}, ErrNotFound
		}
		return RuntimeConfig{}, err
	}
	volumes, env, _, err := s.loadAppConfig(ctx, appID)
	if err != nil {
		return RuntimeConfig{}, err
	}
	mounts := make([]validate.VolumeMount, 0, len(volumes))
	for _, item := range volumes {
		mounts = append(mounts, validate.VolumeMount{Name: item.Name, Path: item.Path, Service: item.Service})
	}
	secrets, err := s.openSecrets(ctx, appID)
	if err != nil {
		return RuntimeConfig{}, err
	}
	return RuntimeConfig{CPULimit: cpu, MemoryLimitMiB: mem, Volumes: mounts, Env: env, Secrets: secrets}, nil
}

func (s *Store) runtimeFromPending(pending pendingConfig) (RuntimeConfig, error) {
	secrets := make([]validate.EnvVar, 0, len(pending.Secrets))
	for _, item := range pending.Secrets {
		plain, err := secretbox.Open(s.configKey, item.Ciphertext)
		if err != nil {
			return RuntimeConfig{}, err
		}
		secrets = append(secrets, validate.EnvVar{Name: item.Name, Value: plain})
	}
	env := pending.Env
	if env == nil {
		env = []validate.EnvVar{}
	}
	volumes := pending.Volumes
	if volumes == nil {
		volumes = []validate.VolumeMount{}
	}
	return RuntimeConfig{CPULimit: pending.CPULimit, MemoryLimitMiB: pending.MemoryLimitMiB, Volumes: volumes, Env: env, Secrets: secrets}, nil
}

func (s *Store) openSecrets(ctx context.Context, appID string) ([]validate.EnvVar, error) {
	rows, err := s.pool.Query(ctx, `SELECT name, ciphertext FROM application_secrets WHERE application_id=$1 ORDER BY name`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []validate.EnvVar{}
	for rows.Next() {
		var name, cipher string
		if err := rows.Scan(&name, &cipher); err != nil {
			return nil, err
		}
		plain, err := secretbox.Open(s.configKey, cipher)
		if err != nil {
			return nil, err
		}
		out = append(out, validate.EnvVar{Name: name, Value: plain})
	}
	return out, rows.Err()
}

func (s *Store) loadAppConfig(ctx context.Context, appID string) ([]Volume, []validate.EnvVar, []string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, application_id, environment_id, name, mount_path, service, docker_name
		FROM application_volumes WHERE application_id=$1 ORDER BY name
	`, appID)
	if err != nil {
		return nil, nil, nil, err
	}
	volumes := []Volume{}
	for rows.Next() {
		item, err := scanVolume(rows)
		if err != nil {
			rows.Close()
			return nil, nil, nil, err
		}
		volumes = append(volumes, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}
	envRows, err := s.pool.Query(ctx, `SELECT name, value FROM application_env WHERE application_id=$1 ORDER BY name`, appID)
	if err != nil {
		return nil, nil, nil, err
	}
	env := []validate.EnvVar{}
	for envRows.Next() {
		var item validate.EnvVar
		if err := envRows.Scan(&item.Name, &item.Value); err != nil {
			envRows.Close()
			return nil, nil, nil, err
		}
		env = append(env, item)
	}
	envRows.Close()
	if err := envRows.Err(); err != nil {
		return nil, nil, nil, err
	}
	nameRows, err := s.pool.Query(ctx, `SELECT name FROM application_secrets WHERE application_id=$1 ORDER BY name`, appID)
	if err != nil {
		return nil, nil, nil, err
	}
	names := []string{}
	for nameRows.Next() {
		var name string
		if err := nameRows.Scan(&name); err != nil {
			nameRows.Close()
			return nil, nil, nil, err
		}
		names = append(names, name)
	}
	nameRows.Close()
	return volumes, env, names, nameRows.Err()
}

func (s *Store) configView(ctx context.Context, appID string) (ConfigView, error) {
	var cpu string
	var mem *int
	if err := s.pool.QueryRow(ctx, `SELECT cpu_limit, memory_limit_mib FROM applications WHERE id=$1`, appID).Scan(&cpu, &mem); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ConfigView{}, ErrNotFound
		}
		return ConfigView{}, err
	}
	volumes, env, names, err := s.loadAppConfig(ctx, appID)
	if err != nil {
		return ConfigView{}, err
	}
	return ConfigView{CPULimit: cpu, MemoryLimitMiB: mem, Volumes: volumes, Env: env, SecretNames: names}, nil
}

func scanVolume(row pgx.Row) (Volume, error) {
	var item Volume
	err := row.Scan(&item.ID, &item.ApplicationID, &item.EnvironmentID, &item.Name, &item.Path, &item.Service, &item.DockerName)
	return item, err
}

func rejectVolumeJob(ctx context.Context, tx pgx.Tx, environmentID, volumeID string) error {
	rows, err := tx.Query(ctx, `
		SELECT payload FROM jobs
		WHERE environment_id=$1 AND type='volume_delete' AND status IN ('queued', 'running')
	`, environmentID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return err
		}
		var body jobspec.VolumeDelete
		if err := json.Unmarshal(payload, &body); err != nil {
			return err
		}
		if body.VolumeID == volumeID {
			return ErrJobActive
		}
	}
	return rows.Err()
}

func currentImageRefs(ctx context.Context, tx pgx.Tx, appID string) (map[string]string, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `
		SELECT image_refs FROM deployments
		WHERE application_id=$1 AND status='succeeded'
		ORDER BY created_at DESC
		LIMIT 1
	`, appID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeImageRefsMap(raw), nil
}

func currentComposeRuntime(ctx context.Context, tx pgx.Tx, appID string) (map[string]jobspec.ComposeService, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `
		SELECT compose_runtime FROM deployments
		WHERE application_id=$1 AND status='succeeded'
		ORDER BY created_at DESC
		LIMIT 1
	`, appID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string]jobspec.ComposeService{}, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeComposeRuntime(raw), nil
}

func decodeComposeRuntime(raw []byte) map[string]jobspec.ComposeService {
	out := map[string]jobspec.ComposeService{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		return map[string]jobspec.ComposeService{}
	}
	return out
}

func decodeImageRefs(raw []byte) []string {
	m := decodeImageRefsMap(raw)
	out := make([]string, 0, len(m))
	for _, ref := range m {
		out = append(out, ref)
	}
	return out
}

func decodeImageRefsMap(raw []byte) map[string]string {
	out := map[string]string{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		return map[string]string{}
	}
	return out
}

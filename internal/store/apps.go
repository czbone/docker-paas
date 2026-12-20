package store

import (
	"context"
	"encoding/json"
	"errors"

	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
	"docker-paas/internal/runtime"
	"docker-paas/internal/validate"

	"github.com/jackc/pgx/v5"
)

// CreateApplication stores the definition and queues the first deploy.
func (s *Store) CreateApplication(ctx context.Context, in AppInput) (Application, Deployment, Job, error) {
	normalized, err := validate.NormalizeApp(in)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if !id.Valid(normalized.EnvironmentID) {
		return Application{}, Deployment{}, Job{}, ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.reap(ctx, tx); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := s.gateEnvironment(ctx, tx, normalized.EnvironmentID); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	envID := normalized.EnvironmentID
	envName, err := environmentNameTx(ctx, tx, envID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := validate.RejectLocalHostPort(envName, normalized.HostPort); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := rejectDuplicateApplication(ctx, tx, normalized.Name, envID, normalized.HostPort); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	appID := newID()
	depID := newID()
	name, err := id.ContainerName(appID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO applications (
			id, name, repo_url, branch, dockerfile_path, host_port, container_port, desired_state, environment_id,
			runtime, compose_path, published_service, cpu_limit, memory_limit_mib
		) VALUES ($1, $2, $3, $4, $5, $6, $7, 'running', $8, $9, $10, $11, $12, $13)
	`, appID, normalized.Name, normalized.RepoURL, normalized.Branch, normalized.DockerfilePath, normalized.HostPort, normalized.ContainerPort, envID,
		normalized.Runtime, normalized.ComposePath, normalized.PublishedService, normalized.CPULimit, normalized.MemoryLimitMiB)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO deployment_targets (id, application_id, environment_id)
		VALUES ($1, $2, $3)
	`, newID(), appID, envID); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := s.replaceAppConfig(ctx, tx, appID, envID, normalized.Runtime, validate.ConfigInput{
		CPULimit:       normalized.CPULimit,
		MemoryLimitMiB: normalized.MemoryLimitMiB,
		Volumes:        normalized.Volumes,
		Env:            normalized.Env,
		Secrets:        normalized.Secrets,
	}, false); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := insertDeployment(ctx, tx, depID, appID, "deploy", normalized); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	network, resolver := s.placementNetwork(envName)
	payload, err := json.Marshal(jobspec.Deploy{
		ApplicationID:    appID,
		DeploymentID:     depID,
		RepoURL:          normalized.RepoURL,
		Branch:           normalized.Branch,
		DockerfilePath:   normalized.DockerfilePath,
		HostPort:         normalized.HostPort,
		ContainerPort:    normalized.ContainerPort,
		ContainerName:    name,
		Network:          network,
		Hostnames:        []string{},
		CertResolver:     resolver,
		Runtime:          normalized.Runtime,
		ComposePath:      normalized.ComposePath,
		PublishedService: normalized.PublishedService,
	})
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	jobID := newID()
	if err := insertJob(ctx, tx, jobID, appID, envID, &depID, "deploy", payload); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	return s.loadDeployResult(ctx, appID, depID, jobID)
}

// Redeploy queues another deploy of the stored definition.
func (s *Store) Redeploy(ctx context.Context, appID string) (Application, Deployment, Job, error) {
	if !validID(appID) {
		return Application{}, Deployment{}, Job{}, ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.reap(ctx, tx); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := lockSingleton(ctx, tx); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	var in AppInput
	var envID string
	err = tx.QueryRow(ctx, `
		SELECT name, repo_url, branch, dockerfile_path, host_port, container_port, environment_id,
		       runtime, compose_path, published_service
		FROM applications WHERE id=$1 FOR UPDATE
	`, appID).Scan(&in.Name, &in.RepoURL, &in.Branch, &in.DockerfilePath, &in.HostPort, &in.ContainerPort, &envID,
		&in.Runtime, &in.ComposePath, &in.PublishedService)
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, Deployment{}, Job{}, ErrNotFound
	}
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := gateCapabilities(ctx, tx, envID); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := rejectActiveJob(ctx, tx, appID); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	envName, err := environmentNameTx(ctx, tx, envID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	hostnames, err := listHostnamesTx(ctx, tx, appID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE applications SET desired_state='running', updated_at=now() WHERE id=$1`, appID); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	depID := newID()
	if err := insertDeployment(ctx, tx, depID, appID, "deploy", in); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	name, err := id.ContainerName(appID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	network, resolver := s.placementNetwork(envName)
	payload, err := json.Marshal(jobspec.Deploy{
		ApplicationID:    appID,
		DeploymentID:     depID,
		RepoURL:          in.RepoURL,
		Branch:           in.Branch,
		DockerfilePath:   in.DockerfilePath,
		HostPort:         in.HostPort,
		ContainerPort:    in.ContainerPort,
		ContainerName:    name,
		Network:          network,
		Hostnames:        hostnames,
		CertResolver:     resolver,
		Runtime:          in.Runtime,
		ComposePath:      in.ComposePath,
		PublishedService: in.PublishedService,
	})
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	jobID := newID()
	if err := insertJob(ctx, tx, jobID, appID, envID, &depID, "deploy", payload); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	return s.loadDeployResult(ctx, appID, depID, jobID)
}

// StopApplication queues removal of the application's container.
func (s *Store) StopApplication(ctx context.Context, appID string) (Job, error) {
	if !validID(appID) {
		return Job{}, ErrNotFound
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
	var envID string
	err = tx.QueryRow(ctx, `SELECT environment_id FROM applications WHERE id=$1 FOR UPDATE`, appID).Scan(&envID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err != nil {
		return Job{}, err
	}
	if err := gateCapabilities(ctx, tx, envID); err != nil {
		return Job{}, err
	}
	if err := rejectActiveJob(ctx, tx, appID); err != nil {
		return Job{}, err
	}
	name, err := id.ContainerName(appID)
	if err != nil {
		return Job{}, err
	}
	payload, err := json.Marshal(jobspec.Stop{ApplicationID: appID, ContainerName: name})
	if err != nil {
		return Job{}, err
	}
	jobID := newID()
	if err := insertJob(ctx, tx, jobID, appID, envID, nil, "stop", payload); err != nil {
		return Job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Job{}, err
	}
	return s.getJob(ctx, jobID)
}

// DeleteApplication queues removal of the application's local images.
// The application row is removed only after that job succeeds.
func (s *Store) DeleteApplication(ctx context.Context, appID string) (Job, error) {
	if !validID(appID) {
		return Job{}, ErrNotFound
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
	var desired, observed, envID, currentImage string
	err = tx.QueryRow(ctx, `
		SELECT desired_state, observed_status, environment_id, image_ref
		FROM applications WHERE id=$1 FOR UPDATE
	`, appID).Scan(&desired, &observed, &envID, &currentImage)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err != nil {
		return Job{}, err
	}
	if desired != "stopped" || observed == "running" {
		return Job{}, ErrNotStopped
	}
	if err := rejectActiveJob(ctx, tx, appID); err != nil {
		return Job{}, err
	}
	if err := gateCapabilities(ctx, tx, envID); err != nil {
		return Job{}, err
	}
	rows, err := tx.Query(ctx, `SELECT id, image_ref, image_refs FROM deployments WHERE application_id=$1`, appID)
	if err != nil {
		return Job{}, err
	}
	refs := []string{}
	seen := map[string]bool{}
	add := func(ref string) {
		if ref == "" || seen[ref] {
			return
		}
		seen[ref] = true
		refs = append(refs, ref)
	}
	add(currentImage)
	for rows.Next() {
		var depID, image string
		var rawRefs []byte
		if err := rows.Scan(&depID, &image, &rawRefs); err != nil {
			rows.Close()
			return Job{}, err
		}
		tag, err := id.ImageRef(appID, depID)
		if err != nil {
			rows.Close()
			return Job{}, err
		}
		add(tag)
		add(image)
		for _, ref := range decodeImageRefs(rawRefs) {
			add(ref)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Job{}, err
	}
	rows.Close()
	payload, err := json.Marshal(jobspec.Delete{ApplicationID: appID, ImageRefs: refs})
	if err != nil {
		return Job{}, err
	}
	jobID := newID()
	if err := insertJob(ctx, tx, jobID, appID, envID, nil, "delete", payload); err != nil {
		return Job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Job{}, err
	}
	return s.getJob(ctx, jobID)
}

// Rollback queues a start of the newest successful local image that differs from the current one.
func (s *Store) Rollback(ctx context.Context, appID string) (Application, Deployment, Job, error) {
	if !validID(appID) {
		return Application{}, Deployment{}, Job{}, ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.reap(ctx, tx); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := lockSingleton(ctx, tx); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	var in AppInput
	var envID, currentImage string
	err = tx.QueryRow(ctx, `
		SELECT name, repo_url, branch, dockerfile_path, host_port, container_port, environment_id, image_ref,
		       runtime, compose_path, published_service
		FROM applications WHERE id=$1 FOR UPDATE
	`, appID).Scan(&in.Name, &in.RepoURL, &in.Branch, &in.DockerfilePath, &in.HostPort, &in.ContainerPort, &envID, &currentImage,
		&in.Runtime, &in.ComposePath, &in.PublishedService)
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, Deployment{}, Job{}, ErrNotFound
	}
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := gateCapabilities(ctx, tx, envID); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := rejectActiveJob(ctx, tx, appID); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	envName, err := environmentNameTx(ctx, tx, envID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	hostnames, err := listHostnamesTx(ctx, tx, appID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	var image string
	var rawRefs, rawRuntime []byte
	err = tx.QueryRow(ctx, `
		SELECT image_ref, image_refs, compose_runtime FROM deployments
		WHERE application_id=$1 AND status='succeeded' AND image_ref <> '' AND image_ref <> $2
		ORDER BY created_at DESC
		LIMIT 1
	`, appID, currentImage).Scan(&image, &rawRefs, &rawRuntime)
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, Deployment{}, Job{}, ErrNothingToRollback
	}
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	imageRefs := decodeImageRefsMap(rawRefs)
	composeRuntime := decodeComposeRuntime(rawRuntime)
	if _, err := tx.Exec(ctx, `UPDATE applications SET desired_state='running', updated_at=now() WHERE id=$1`, appID); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	depID := newID()
	if err := insertDeployment(ctx, tx, depID, appID, "rollback", in); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	name, err := id.ContainerName(appID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	network, resolver := s.placementNetwork(envName)
	payload, err := json.Marshal(jobspec.Rollback{
		ApplicationID:    appID,
		DeploymentID:     depID,
		ImageRef:         image,
		HostPort:         in.HostPort,
		ContainerPort:    in.ContainerPort,
		ContainerName:    name,
		Network:          network,
		Hostnames:        hostnames,
		CertResolver:     resolver,
		Runtime:          in.Runtime,
		PublishedService: in.PublishedService,
		ImageRefs:        imageRefs,
		ComposeRuntime:   composeRuntime,
	})
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	jobID := newID()
	if err := insertJob(ctx, tx, jobID, appID, envID, &depID, "rollback", payload); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	return s.loadDeployResult(ctx, appID, depID, jobID)
}

// ListApplications returns applications without log text.
func (s *Store) ListApplications(ctx context.Context) ([]Application, error) {
	rows, err := s.pool.Query(ctx, applicationSelect+` ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Application{}
	for rows.Next() {
		app, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		app.LogTail = ""
		out = append(out, app)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachHostnames(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetApplication returns the application, recent deployments, and recent jobs.
func (s *Store) GetApplication(ctx context.Context, appID string) (ApplicationDetail, error) {
	if !validID(appID) {
		return ApplicationDetail{}, ErrNotFound
	}
	app, err := s.getApp(ctx, appID)
	if err != nil {
		return ApplicationDetail{}, err
	}
	deps, err := s.listDeployments(ctx, appID)
	if err != nil {
		return ApplicationDetail{}, err
	}
	jobs, err := s.listJobs(ctx, appID)
	if err != nil {
		return ApplicationDetail{}, err
	}
	rollbackImage, err := s.rollbackImage(ctx, appID, app.ImageRef)
	if err != nil {
		return ApplicationDetail{}, err
	}
	hostnames := app.Hostnames
	if hostnames == nil {
		hostnames = []string{}
	}
	volumes, env, secretNames, err := s.loadAppConfig(ctx, appID)
	if err != nil {
		return ApplicationDetail{}, err
	}
	return ApplicationDetail{
		Application: app, Deployments: deps, Jobs: jobs, RollbackImageRef: rollbackImage, Hostnames: hostnames,
		Volumes: volumes, Env: env, SecretNames: secretNames,
	}, nil
}

// GetDeployment returns one deployment.
func (s *Store) GetDeployment(ctx context.Context, depID string) (Deployment, error) {
	if !validID(depID) {
		return Deployment{}, ErrNotFound
	}
	row := s.pool.QueryRow(ctx, deploymentSelect+` WHERE id=$1`, depID)
	dep, err := scanDeployment(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deployment{}, ErrNotFound
	}
	return dep, err
}

// Logs returns the stored log tail.
func (s *Store) Logs(ctx context.Context, appID string) (LogView, error) {
	app, err := s.getApp(ctx, appID)
	if err != nil {
		return LogView{}, err
	}
	return LogView{
		ApplicationID:  app.ID,
		Logs:           app.LogTail,
		ObservedStatus: app.ObservedStatus,
		ObservedAt:     app.ObservedAt,
	}, nil
}

// ClaimJob marks the oldest queued job for one environment as running.
func (s *Store) ClaimJob(ctx context.Context, environmentID string) (Job, error) {
	if !validID(environmentID) {
		return Job{}, ErrNoJob
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Job{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockSingleton(ctx, tx); err != nil {
		return Job{}, err
	}
	if err := s.reap(ctx, tx); err != nil {
		return Job{}, err
	}
	row := tx.QueryRow(ctx, `
		WITH next AS (
			SELECT id FROM jobs
			WHERE status = 'queued' AND environment_id = $1
			  AND NOT (
				type = 'restore' AND EXISTS (
					SELECT 1 FROM restore_runs r WHERE r.job_id = jobs.id AND r.phase = 'pre_backup'
				)
			  )
			ORDER BY created_at
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		UPDATE jobs j
		SET status = 'running', started_at = now()
		FROM next
		WHERE j.id = next.id
		RETURNING j.id, j.application_id, j.deployment_id, j.type, j.status, j.payload, j.error, j.created_at, j.started_at, j.finished_at
	`, environmentID)
	job, err := scanJob(row)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := tx.Commit(ctx); err != nil {
			return Job{}, err
		}
		return Job{}, ErrNoJob
	}
	if err != nil {
		return Job{}, err
	}
	if job.DeploymentID != "" {
		if _, err := tx.Exec(ctx, `UPDATE deployments SET status='running' WHERE id=$1 AND status='queued'`, job.DeploymentID); err != nil {
			return Job{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Job{}, err
	}
	return job, nil
}

// FinishJob records a terminal result. Repeating a finished job succeeds without changing it.
// A job owned by another environment is not found.
func (s *Store) FinishJob(ctx context.Context, environmentID, jobID string, res JobResult) error {
	if res.Status != "succeeded" && res.Status != "failed" {
		return ErrInvalid
	}
	if !validID(jobID) || !validID(environmentID) {
		return ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var status, jobType, ownerID string
	var appID, depID *string
	var payload []byte
	err = tx.QueryRow(ctx, `SELECT status, application_id, deployment_id, type, environment_id, payload FROM jobs WHERE id=$1 FOR UPDATE`, jobID).
		Scan(&status, &appID, &depID, &jobType, &ownerID, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if ownerID != environmentID {
		return ErrNotFound
	}
	if status == "succeeded" || status == "failed" {
		return nil
	}
	if status != "running" {
		return ErrInvalid
	}
	res.Error = tail(res.Error, 4000)
	res.Logs = tail(res.Logs, 16000)
	resultJSON, err := json.Marshal(map[string]any{
		"container_id":       res.ContainerID,
		"image_ref":          res.ImageRef,
		"logs":               res.Logs,
		"image_refs":         res.ImageRefs,
		"compose_runtime":    res.ComposeRuntime,
		"restic_snapshot_id": res.ResticSnapshotID,
		"warnings":           res.Warnings,
		"restore_phase":      res.RestorePhase,
		"units":              res.Units,
	})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE jobs SET status=$2, error=$3, result=$4::jsonb, finished_at=now() WHERE id=$1
	`, jobID, res.Status, res.Error, string(resultJSON)); err != nil {
		return err
	}
	if depID != nil {
		refsJSON, marshalErr := json.Marshal(res.ImageRefs)
		if marshalErr != nil {
			return marshalErr
		}
		if res.ImageRefs == nil {
			refsJSON = []byte(`{}`)
		}
		runtimeJSON, marshalErr := json.Marshal(res.ComposeRuntime)
		if marshalErr != nil {
			return marshalErr
		}
		if res.ComposeRuntime == nil {
			runtimeJSON = []byte(`{}`)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE deployments
			SET status=$2, error=$3, image_ref=$4, container_id=$5, image_refs=$6::jsonb, compose_runtime=$7::jsonb, finished_at=now()
			WHERE id=$1
		`, *depID, res.Status, res.Error, res.ImageRef, res.ContainerID, string(refsJSON), string(runtimeJSON)); err != nil {
			return err
		}
	}
	app := ""
	if appID != nil {
		app = *appID
	}
	switch jobType {
	case "deploy", "rollback":
		if res.Status == "succeeded" {
			_, err = tx.Exec(ctx, `
				UPDATE applications
				SET container_id=$2, image_ref=$3, observed_status='running', desired_state='running',
				    health_status='none', log_tail=$4, observed_at=now(), updated_at=now()
				WHERE id=$1
			`, app, res.ContainerID, res.ImageRef, res.Logs)
		} else if res.ObservedStatus == "missing" {
			_, err = tx.Exec(ctx, `
				UPDATE applications
				SET observed_status='missing', container_id='', health_status='none',
				    log_tail=CASE WHEN $2 <> '' THEN $2 ELSE log_tail END,
				    observed_at=now(), updated_at=now()
				WHERE id=$1
			`, app, res.Logs)
		} else if res.Logs != "" {
			_, err = tx.Exec(ctx, `UPDATE applications SET log_tail=$2, updated_at=now() WHERE id=$1`, app, res.Logs)
		}
	case "stop":
		if res.Status == "succeeded" {
			_, err = tx.Exec(ctx, `
				UPDATE applications
				SET desired_state='stopped', container_id='', observed_status='missing', health_status='none',
				    log_tail=CASE WHEN $2 <> '' THEN $2 ELSE log_tail END,
				    observed_at=now(), updated_at=now()
				WHERE id=$1
			`, app, res.Logs)
		}
	case "delete":
		if res.Status == "succeeded" {
			_, err = tx.Exec(ctx, `DELETE FROM applications WHERE id=$1`, app)
		}
	case "publish":
		if res.Status == "succeeded" {
			_, err = tx.Exec(ctx, `
				UPDATE applications
				SET container_id=$2, observed_status='running', desired_state='running',
				    health_status='none', log_tail=CASE WHEN $3 <> '' THEN $3 ELSE log_tail END,
				    observed_at=now(), updated_at=now()
				WHERE id=$1
			`, app, res.ContainerID, res.Logs)
			if err == nil {
				err = applyPublishedHostnames(ctx, tx, app, payload)
			}
		} else if res.ObservedStatus == "missing" {
			_, err = tx.Exec(ctx, `
				UPDATE applications
				SET observed_status='missing', container_id='', health_status='none',
				    log_tail=CASE WHEN $2 <> '' THEN $2 ELSE log_tail END,
				    observed_at=now(), updated_at=now()
				WHERE id=$1
			`, app, res.Logs)
		} else if res.Logs != "" {
			_, err = tx.Exec(ctx, `UPDATE applications SET log_tail=$2, updated_at=now() WHERE id=$1`, app, res.Logs)
		}
	case "configure":
		if res.Status == "succeeded" {
			err = s.applyPendingConfig(ctx, tx, app, jobID)
			if err == nil {
				_, err = tx.Exec(ctx, `
					UPDATE applications
					SET container_id=$2, observed_status='running', desired_state='running',
					    health_status='none', log_tail=CASE WHEN $3 <> '' THEN $3 ELSE log_tail END,
					    observed_at=now(), updated_at=now()
					WHERE id=$1
				`, app, res.ContainerID, res.Logs)
			}
		} else {
			_, err = tx.Exec(ctx, `DELETE FROM application_config_pending WHERE application_id=$1`, app)
			if err == nil && res.ObservedStatus == "missing" {
				_, err = tx.Exec(ctx, `
					UPDATE applications
					SET observed_status='missing', container_id='', health_status='none',
					    log_tail=CASE WHEN $2 <> '' THEN $2 ELSE log_tail END,
					    observed_at=now(), updated_at=now()
					WHERE id=$1
				`, app, res.Logs)
			} else if err == nil && res.Logs != "" {
				_, err = tx.Exec(ctx, `UPDATE applications SET log_tail=$2, updated_at=now() WHERE id=$1`, app, res.Logs)
			}
		}
	case "volume_delete":
		if res.Status == "succeeded" {
			var body jobspec.VolumeDelete
			if err = json.Unmarshal(payload, &body); err == nil {
				_, err = tx.Exec(ctx, `DELETE FROM application_volumes WHERE id=$1`, body.VolumeID)
			}
		}
	case "backup":
		err = s.finishBackup(ctx, tx, jobID, payload, res)
	case "restore":
		err = s.finishRestore(ctx, tx, jobID, app, payload, res)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func lockSingleton(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(4815162342)`)
	return err
}

func (s *Store) gateEnvironment(ctx context.Context, tx pgx.Tx, environmentID string) error {
	if err := lockSingleton(ctx, tx); err != nil {
		return err
	}
	return gateCapabilities(ctx, tx, environmentID)
}

func gateCapabilities(ctx context.Context, tx pgx.Tx, environmentID string) error {
	var status, mode, detected string
	var fresh bool
	err := tx.QueryRow(ctx, `
		SELECT status, runtime_mode, detected_mode,
		       last_seen_at IS NOT NULL AND last_seen_at > now() - ($2 * interval '1 second')
		FROM docker_environments
		WHERE id=$1
		FOR UPDATE
	`, environmentID, runtime.AgentFreshSeconds).Scan(&status, &mode, &detected, &fresh)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !fresh {
		return ErrAgentOffline
	}
	if !runtime.CapabilityFor(fresh, status, mode, detected).Deploy {
		return ErrModeMismatch
	}
	return nil
}

func (s *Store) reap(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `
		UPDATE deployments d
		SET status='failed', error='処理が時間内に完了しませんでした', finished_at=now()
		FROM jobs j
		WHERE d.id = j.deployment_id
		  AND j.status='running'
		  AND j.started_at < now() - interval '30 minutes'
		  AND d.status IN ('queued', 'running')
	`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE jobs
		SET status='failed', error='処理が時間内に完了しませんでした', finished_at=now()
		WHERE status='running'
		  AND (
			(type NOT IN ('backup', 'restore') AND started_at < now() - interval '30 minutes')
			OR (type IN ('backup', 'restore') AND started_at < now() - interval '120 minutes')
		  )
	`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE backup_snapshots
		SET status='failed', error='処理が時間内に完了しませんでした', finished_at=now()
		WHERE status <> 'succeeded' AND finished_at IS NULL
		  AND job_id IN (SELECT id FROM jobs WHERE status='failed' AND error='処理が時間内に完了しませんでした')
	`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE restore_runs
		SET phase='failed', error='処理が時間内に完了しませんでした', finished_at=now()
		WHERE phase IN ('pre_backup', 'restoring')
		  AND job_id IN (SELECT id FROM jobs WHERE status='failed' AND error='処理が時間内に完了しませんでした')
	`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		DELETE FROM application_config_pending
		WHERE job_id IN (SELECT id FROM jobs WHERE status='failed' AND error='処理が時間内に完了しませんでした')
	`)
	return err
}

func rejectActiveJob(ctx context.Context, tx pgx.Tx, appID string) error {
	var active bool
	err := tx.QueryRow(ctx, `
		SELECT exists(
			SELECT 1 FROM jobs WHERE application_id=$1 AND status IN ('queued', 'running')
		)
	`, appID).Scan(&active)
	if err != nil {
		return err
	}
	if active {
		return ErrJobActive
	}
	return nil
}

func insertDeployment(ctx context.Context, tx pgx.Tx, depID, appID, action string, in AppInput) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO deployments (
			id, application_id, repo_url, branch, dockerfile_path, host_port, container_port, action, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'queued')
	`, depID, appID, in.RepoURL, in.Branch, in.DockerfilePath, in.HostPort, in.ContainerPort, action)
	return err
}

func insertJob(ctx context.Context, tx pgx.Tx, jobID, appID, environmentID string, depID *string, jobType string, payload []byte) error {
	var app any
	if appID != "" {
		app = appID
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO jobs (id, application_id, deployment_id, type, status, payload, environment_id)
		VALUES ($1, $2, $3, $4, 'queued', $5::jsonb, $6)
	`, jobID, app, depID, jobType, string(payload), environmentID)
	return err
}

func (s *Store) loadDeployResult(ctx context.Context, appID, depID, jobID string) (Application, Deployment, Job, error) {
	app, err := s.getApp(ctx, appID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	dep, err := s.GetDeployment(ctx, depID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	job, err := s.getJob(ctx, jobID)
	if err != nil {
		return Application{}, Deployment{}, Job{}, err
	}
	return app, dep, job, nil
}

func (s *Store) getApp(ctx context.Context, appID string) (Application, error) {
	if !validID(appID) {
		return Application{}, ErrNotFound
	}
	app, err := scanApplication(s.pool.QueryRow(ctx, applicationSelect+` WHERE id=$1`, appID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, ErrNotFound
	}
	if err != nil {
		return Application{}, err
	}
	hostnames, err := s.applicationHostnames(ctx, app.ID)
	if err != nil {
		return Application{}, err
	}
	app.Hostnames = hostnames
	volumes, env, secretNames, err := s.loadAppConfig(ctx, app.ID)
	if err != nil {
		return Application{}, err
	}
	app.Volumes = volumes
	app.Env = env
	app.SecretNames = secretNames
	return app, nil
}

func (s *Store) listDeployments(ctx context.Context, appID string) ([]Deployment, error) {
	rows, err := s.pool.Query(ctx, deploymentSelect+` WHERE application_id=$1 ORDER BY created_at DESC LIMIT 20`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Deployment{}
	for rows.Next() {
		item, err := scanDeployment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) listJobs(ctx context.Context, appID string) ([]Job, error) {
	rows, err := s.pool.Query(ctx, jobSelect+` WHERE application_id=$1 ORDER BY created_at DESC LIMIT 20`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		item, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) rollbackImage(ctx context.Context, appID, current string) (string, error) {
	var image string
	err := s.pool.QueryRow(ctx, `
		SELECT image_ref FROM deployments
		WHERE application_id=$1 AND status='succeeded' AND image_ref <> '' AND image_ref <> $2
		ORDER BY created_at DESC
		LIMIT 1
	`, appID, current).Scan(&image)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return image, err
}

// GetJob returns one job by ID.
func (s *Store) GetJob(ctx context.Context, jobID string) (Job, error) {
	return s.getJob(ctx, jobID)
}

func (s *Store) getJob(ctx context.Context, jobID string) (Job, error) {
	job, err := scanJob(s.pool.QueryRow(ctx, jobSelect+` WHERE id=$1`, jobID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	return job, err
}

const applicationSelect = `
	SELECT id, name, repo_url, branch, dockerfile_path, host_port, container_port,
	       environment_id, desired_state, observed_status, health_status, container_id, image_ref, log_tail,
	       observed_at, created_at, updated_at, runtime, compose_path, published_service, cpu_limit, memory_limit_mib
	FROM applications
`

const deploymentSelect = `
	SELECT id, application_id, repo_url, branch, dockerfile_path, host_port, container_port,
	       action, status, image_ref, container_id, error, created_at, finished_at
	FROM deployments
`

const jobSelect = `
	SELECT id, application_id, deployment_id, type, status, payload, error, created_at, started_at, finished_at
	FROM jobs
`

func scanApplication(row pgx.Row) (Application, error) {
	var app Application
	err := row.Scan(
		&app.ID, &app.Name, &app.RepoURL, &app.Branch, &app.DockerfilePath, &app.HostPort, &app.ContainerPort,
		&app.EnvironmentID, &app.DesiredState, &app.ObservedStatus, &app.HealthStatus, &app.ContainerID, &app.ImageRef, &app.LogTail,
		&app.ObservedAt, &app.CreatedAt, &app.UpdatedAt, &app.Runtime, &app.ComposePath, &app.PublishedService, &app.CPULimit, &app.MemoryLimitMiB,
	)
	if app.Hostnames == nil {
		app.Hostnames = []string{}
	}
	return app, err
}

func scanDeployment(row pgx.Row) (Deployment, error) {
	var dep Deployment
	err := row.Scan(
		&dep.ID, &dep.ApplicationID, &dep.RepoURL, &dep.Branch, &dep.DockerfilePath, &dep.HostPort, &dep.ContainerPort,
		&dep.Action, &dep.Status, &dep.ImageRef, &dep.ContainerID, &dep.Error, &dep.CreatedAt, &dep.FinishedAt,
	)
	return dep, err
}

func scanJob(row pgx.Row) (Job, error) {
	var job Job
	var appID, depID *string
	err := row.Scan(
		&job.ID, &appID, &depID, &job.Type, &job.Status, &job.Payload, &job.Error,
		&job.CreatedAt, &job.StartedAt, &job.FinishedAt,
	)
	if err != nil {
		return Job{}, err
	}
	if appID != nil {
		job.ApplicationID = *appID
	}
	if depID != nil {
		job.DeploymentID = *depID
	}
	if len(job.Payload) == 0 {
		job.Payload = json.RawMessage(`{}`)
	}
	return job, nil
}

func rejectDuplicateApplication(ctx context.Context, tx pgx.Tx, name, environmentID string, hostPort int) error {
	var nameTaken, portTaken bool
	err := tx.QueryRow(ctx, `
		SELECT
			exists(SELECT 1 FROM applications WHERE name=$1),
			exists(SELECT 1 FROM applications WHERE environment_id=$2 AND host_port=$3)
	`, name, environmentID, hostPort).Scan(&nameTaken, &portTaken)
	if err != nil {
		return err
	}
	if nameTaken {
		return ErrApplicationNameInUse
	}
	if portTaken {
		return ErrPortInUse
	}
	return nil
}

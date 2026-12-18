package store

import (
	"context"
	"encoding/json"
	"errors"

	"docker-paas/internal/id"
	"docker-paas/internal/jobspec"
	"docker-paas/internal/validate"

	"github.com/jackc/pgx/v5"
)

const localNetwork = "docker-paas"

// ListAdminHostnames returns the management UI SSL hostnames.
func (s *Store) ListAdminHostnames(ctx context.Context) ([]string, error) {
	return listHostnames(ctx, s.pool, `SELECT hostname FROM admin_hostnames ORDER BY hostname`)
}

// AddAdminHostname stores one management UI hostname after both tables are checked.
func (s *Store) AddAdminHostname(ctx context.Context, raw string) ([]string, error) {
	hostname, err := validate.NormalizeHostname(raw)
	if err != nil {
		return nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := lockSingleton(ctx, tx); err != nil {
		return nil, err
	}
	if err := rejectHostnameInUse(ctx, tx, hostname); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admin_hostnames (hostname) VALUES ($1)`, hostname); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.ListAdminHostnames(ctx)
}

// DeleteAdminHostname removes one management UI hostname.
func (s *Store) DeleteAdminHostname(ctx context.Context, raw string) error {
	hostname, err := validate.NormalizeHostname(raw)
	if err != nil {
		return ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockSingleton(ctx, tx); err != nil {
		return err
	}
	var found bool
	if err := tx.QueryRow(ctx, `SELECT exists(SELECT 1 FROM admin_hostnames WHERE hostname=$1)`, hostname).Scan(&found); err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM admin_hostnames WHERE hostname=$1`, hostname); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// AddApplicationHostname adds an SSL hostname to a local application.
func (s *Store) AddApplicationHostname(ctx context.Context, appID, raw string) (HostnameChange, error) {
	hostname, err := validate.NormalizeHostname(raw)
	if err != nil {
		return HostnameChange{}, err
	}
	return s.changeApplicationHostname(ctx, appID, hostname, true)
}

// DeleteApplicationHostname removes an SSL hostname from a local application.
func (s *Store) DeleteApplicationHostname(ctx context.Context, appID, raw string) (HostnameChange, error) {
	hostname, err := validate.NormalizeHostname(raw)
	if err != nil {
		return HostnameChange{}, ErrNotFound
	}
	return s.changeApplicationHostname(ctx, appID, hostname, false)
}

func (s *Store) changeApplicationHostname(ctx context.Context, appID, hostname string, add bool) (HostnameChange, error) {
	if !validID(appID) {
		return HostnameChange{}, ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return HostnameChange{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.reap(ctx, tx); err != nil {
		return HostnameChange{}, err
	}
	if err := lockSingleton(ctx, tx); err != nil {
		return HostnameChange{}, err
	}
	var envID, observed, imageRef, envName, runtime, published string
	var hostPort, containerPort int
	err = tx.QueryRow(ctx, `
		SELECT a.environment_id, a.observed_status, a.image_ref, a.host_port, a.container_port, e.name,
		       a.runtime, a.published_service
		FROM applications a
		JOIN docker_environments e ON e.id = a.environment_id
		WHERE a.id=$1
		FOR UPDATE OF a
	`, appID).Scan(&envID, &observed, &imageRef, &hostPort, &containerPort, &envName, &runtime, &published)
	if errors.Is(err, pgx.ErrNoRows) {
		return HostnameChange{}, ErrNotFound
	}
	if err != nil {
		return HostnameChange{}, err
	}
	if envName != "local" {
		return HostnameChange{}, ErrInvalid
	}
	if err := rejectActiveJob(ctx, tx, appID); err != nil {
		return HostnameChange{}, err
	}
	current, err := listHostnamesTx(ctx, tx, appID)
	if err != nil {
		return HostnameChange{}, err
	}
	next, err := nextHostnames(ctx, tx, appID, current, hostname, add)
	if err != nil {
		return HostnameChange{}, err
	}
	if observed == "running" && imageRef != "" {
		if err := gateCapabilities(ctx, tx, envID); err != nil {
			return HostnameChange{}, err
		}
		name, err := id.ContainerName(appID)
		if err != nil {
			return HostnameChange{}, err
		}
		imageRefs, err := currentImageRefs(ctx, tx, appID)
		if err != nil {
			return HostnameChange{}, err
		}
		composeRuntime, err := currentComposeRuntime(ctx, tx, appID)
		if err != nil {
			return HostnameChange{}, err
		}
		payload, err := json.Marshal(jobspec.Publish{
			ApplicationID:    appID,
			ImageRef:         imageRef,
			Hostnames:        next,
			HostPort:         hostPort,
			ContainerPort:    containerPort,
			ContainerName:    name,
			Network:          localNetwork,
			CertResolver:     s.certResolver,
			Runtime:          runtime,
			PublishedService: published,
			ImageRefs:        imageRefs,
			ComposeRuntime:   composeRuntime,
		})
		if err != nil {
			return HostnameChange{}, err
		}
		jobID := newID()
		if err := insertJob(ctx, tx, jobID, appID, envID, nil, "publish", payload); err != nil {
			return HostnameChange{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return HostnameChange{}, err
		}
		job, err := s.getJob(ctx, jobID)
		if err != nil {
			return HostnameChange{}, err
		}
		return HostnameChange{Hostnames: current, Job: &job}, nil
	}
	if err := replaceApplicationHostnames(ctx, tx, appID, next); err != nil {
		return HostnameChange{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return HostnameChange{}, err
	}
	return HostnameChange{Hostnames: next}, nil
}

func nextHostnames(ctx context.Context, tx pgx.Tx, appID string, current []string, hostname string, add bool) ([]string, error) {
	if add {
		if err := rejectHostnameInUse(ctx, tx, hostname); err != nil {
			return nil, err
		}
		return append(append([]string{}, current...), hostname), nil
	}
	found := false
	next := make([]string, 0, len(current))
	for _, item := range current {
		if item == hostname {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		return nil, ErrNotFound
	}
	return next, nil
}

func rejectHostnameInUse(ctx context.Context, tx pgx.Tx, hostname string) error {
	var taken bool
	err := tx.QueryRow(ctx, `
		SELECT exists(SELECT 1 FROM application_hostnames WHERE hostname=$1)
		    OR exists(SELECT 1 FROM admin_hostnames WHERE hostname=$1)
	`, hostname).Scan(&taken)
	if err != nil {
		return err
	}
	if taken {
		return ErrHostnameInUse
	}
	rows, err := tx.Query(ctx, `
		SELECT payload FROM jobs
		WHERE type='publish' AND status IN ('queued', 'running')
	`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return err
		}
		var body jobspec.Publish
		if err := json.Unmarshal(payload, &body); err != nil {
			return err
		}
		for _, item := range body.Hostnames {
			if item == hostname {
				return ErrHostnameInUse
			}
		}
	}
	return rows.Err()
}

func replaceApplicationHostnames(ctx context.Context, tx pgx.Tx, appID string, hostnames []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM application_hostnames WHERE application_id=$1`, appID); err != nil {
		return err
	}
	for _, hostname := range hostnames {
		if err := rejectHostnameInUse(ctx, tx, hostname); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO application_hostnames (hostname, application_id) VALUES ($1, $2)`, hostname, appID); err != nil {
			return err
		}
	}
	return nil
}

func applyPublishedHostnames(ctx context.Context, tx pgx.Tx, appID string, payload []byte) error {
	var body jobspec.Publish
	if err := json.Unmarshal(payload, &body); err != nil {
		return err
	}
	if body.Hostnames == nil {
		body.Hostnames = []string{}
	}
	return replaceApplicationHostnames(ctx, tx, appID, body.Hostnames)
}

type hostnameQuery interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func listHostnames(ctx context.Context, q hostnameQuery, sql string, args ...any) ([]string, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var hostname string
		if err := rows.Scan(&hostname); err != nil {
			return nil, err
		}
		out = append(out, hostname)
	}
	return out, rows.Err()
}

func listHostnamesTx(ctx context.Context, tx pgx.Tx, appID string) ([]string, error) {
	return listHostnames(ctx, tx, `SELECT hostname FROM application_hostnames WHERE application_id=$1 ORDER BY hostname`, appID)
}

func (s *Store) applicationHostnames(ctx context.Context, appID string) ([]string, error) {
	return listHostnames(ctx, s.pool, `SELECT hostname FROM application_hostnames WHERE application_id=$1 ORDER BY hostname`, appID)
}

func (s *Store) attachHostnames(ctx context.Context, apps []Application) error {
	if len(apps) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx, `SELECT application_id, hostname FROM application_hostnames ORDER BY hostname`)
	if err != nil {
		return err
	}
	defer rows.Close()
	byApp := map[string][]string{}
	for rows.Next() {
		var appID, hostname string
		if err := rows.Scan(&appID, &hostname); err != nil {
			return err
		}
		byApp[appID] = append(byApp[appID], hostname)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range apps {
		names := byApp[apps[i].ID]
		if names == nil {
			names = []string{}
		}
		apps[i].Hostnames = names
	}
	return nil
}

func (s *Store) placementNetwork(envName string) (string, string) {
	if envName != "local" {
		return "", ""
	}
	return localNetwork, s.certResolver
}

func environmentNameTx(ctx context.Context, tx pgx.Tx, environmentID string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `SELECT name FROM docker_environments WHERE id=$1`, environmentID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

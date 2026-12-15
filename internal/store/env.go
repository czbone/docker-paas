package store

import (
	"context"
	"errors"
	"strings"

	"docker-paas/internal/runtime"

	"github.com/jackc/pgx/v5"
)

// ListEnvironments returns the local environment when the agent has connected at least once.
func (s *Store) ListEnvironments(ctx context.Context) ([]Environment, error) {
	rows, err := s.pool.Query(ctx, environmentSelect, runtime.AgentFreshSeconds)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Environment{}
	for rows.Next() {
		env, err := scanEnvironment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, env)
	}
	return out, rows.Err()
}

// Hello registers or refreshes the local environment from the agent's first report.
func (s *Store) Hello(ctx context.Context, rep EngineReport) (Environment, error) {
	rep.Containers = nil
	return s.saveReport(ctx, rep)
}

// Heartbeat refreshes the environment and, when containers is non-nil, the observations.
func (s *Store) Heartbeat(ctx context.Context, rep EngineReport) error {
	_, err := s.saveReport(ctx, rep)
	return err
}

func (s *Store) saveReport(ctx context.Context, rep EngineReport) (Environment, error) {
	rep.EngineVersion = clip(strings.TrimSpace(rep.EngineVersion), 80)
	rep.SwarmState = strings.ToLower(strings.TrimSpace(rep.SwarmState))
	rep.SwarmID = clip(strings.TrimSpace(rep.SwarmID), 128)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Environment{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockSingleton(ctx, tx); err != nil {
		return Environment{}, err
	}
	if err := s.reap(ctx, tx); err != nil {
		return Environment{}, err
	}

	var envID, mode string
	err = tx.QueryRow(ctx, `SELECT id, runtime_mode FROM docker_environments LIMIT 1 FOR UPDATE`).Scan(&envID, &mode)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Environment{}, err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		envID = newID()
		mode = "standalone"
		detected, status := runtime.Interpret(mode, rep.SwarmState)
		_, err = tx.Exec(ctx, `
			INSERT INTO docker_environments
				(id, name, runtime_mode, status, engine_version, swarm_id, swarm_state, detected_mode, last_seen_at)
			VALUES ($1, 'local', $2, $3, $4, $5, $6, $7, now())
		`, envID, mode, status, rep.EngineVersion, rep.SwarmID, rep.SwarmState, detected)
		if err != nil {
			return Environment{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO agents (id, environment_id, name, last_seen_at) VALUES ($1, $2, 'local', now())`, newID(), envID); err != nil {
			return Environment{}, err
		}
	} else {
		detected, status := runtime.Interpret(mode, rep.SwarmState)
		_, err = tx.Exec(ctx, `
			UPDATE docker_environments
			SET status=$2, engine_version=$3, swarm_id=$4, swarm_state=$5, detected_mode=$6, last_seen_at=now()
			WHERE id=$1
		`, envID, status, rep.EngineVersion, rep.SwarmID, rep.SwarmState, detected)
		if err != nil {
			return Environment{}, err
		}
		tag, err := tx.Exec(ctx, `UPDATE agents SET last_seen_at=now() WHERE environment_id=$1`, envID)
		if err != nil {
			return Environment{}, err
		}
		if tag.RowsAffected() == 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO agents (id, environment_id, name, last_seen_at) VALUES ($1, $2, 'local', now())`, newID(), envID); err != nil {
				return Environment{}, err
			}
		}
	}
	if rep.Containers != nil {
		if err := applyObservations(ctx, tx, *rep.Containers); err != nil {
			return Environment{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Environment{}, err
	}
	rows, err := s.pool.Query(ctx, environmentSelect+` WHERE id=$2`, runtime.AgentFreshSeconds, envID)
	if err != nil {
		return Environment{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		return Environment{}, ErrNotFound
	}
	return scanEnvironment(rows)
}

func observedStatus(dockerState string) string {
	switch strings.ToLower(dockerState) {
	case "running", "restarting":
		return "running"
	case "exited", "dead":
		return "exited"
	default:
		return "unknown"
	}
}

func applyObservations(ctx context.Context, tx pgx.Tx, obs []ContainerObservation) error {
	seen := make([]string, 0, len(obs))
	for _, item := range obs {
		appID := item.ApplicationID
		if !validID(appID) {
			name := strings.TrimPrefix(item.Name, "/")
			name = strings.TrimPrefix(name, "docker-paas-app-")
			if validID(name) {
				appID = name
			} else {
				continue
			}
		}
		status := observedStatus(item.Status)
		seen = append(seen, appID)
		_, err := tx.Exec(ctx, `
			UPDATE applications
			SET container_id=$2,
			    observed_status=$3,
			    log_tail=CASE WHEN $4 <> '' THEN $4 ELSE log_tail END,
			    observed_at=now(),
			    updated_at=now()
			WHERE id=$1
		`, appID, clip(item.ID, 80), status, tail(item.Logs, 16000))
		if err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `
		UPDATE applications a
		SET observed_status='missing', container_id='', observed_at=now(), updated_at=now()
		WHERE NOT (a.id = ANY($1))
		  AND a.observed_status <> 'missing'
		  AND NOT EXISTS (
		    SELECT 1 FROM jobs j
		    WHERE j.application_id = a.id AND j.status IN ('queued', 'running')
		  )
	`, seen)
	return err
}

const environmentSelect = `
	SELECT id, name, runtime_mode, status, engine_version, swarm_id, swarm_state, detected_mode, last_seen_at,
	       last_seen_at IS NOT NULL AND last_seen_at > now() - ($1 * interval '1 second') AS fresh
	FROM docker_environments
`

func scanEnvironment(row pgx.Row) (Environment, error) {
	var env Environment
	err := row.Scan(
		&env.ID, &env.Name, &env.RuntimeMode, &env.Status, &env.EngineVersion,
		&env.SwarmID, &env.SwarmState, &env.DetectedMode, &env.LastSeenAt, &env.Fresh,
	)
	if err != nil {
		return Environment{}, err
	}
	env.Capabilities = runtime.CapabilityFor(env.Fresh, env.Status, env.RuntimeMode, env.DetectedMode)
	return env, nil
}

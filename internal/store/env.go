package store

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"

	"docker-paas/internal/runtime"
	"docker-paas/internal/validate"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ListEnvironments returns registered environments, oldest first.
func (s *Store) ListEnvironments(ctx context.Context) ([]Environment, error) {
	rows, err := s.pool.Query(ctx, environmentSelect+` ORDER BY created_at, name`, runtime.AgentFreshSeconds)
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

// GetEnvironment returns one environment. The agent token is not included.
func (s *Store) GetEnvironment(ctx context.Context, environmentID string) (Environment, error) {
	if !validID(environmentID) {
		return Environment{}, ErrNotFound
	}
	env, err := scanEnvironment(s.pool.QueryRow(ctx, environmentSelect+` WHERE id=$2`, runtime.AgentFreshSeconds, environmentID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Environment{}, ErrNotFound
	}
	return env, err
}

// CreateEnvironment registers a standalone environment and a new agent token.
// The plaintext token is returned once and is not stored.
func (s *Store) CreateEnvironment(ctx context.Context, name string) (Environment, string, error) {
	name, err := validate.NormalizeEnvironmentName(name)
	if err != nil {
		return Environment{}, "", err
	}
	raw, hashed, err := newSessionToken()
	if err != nil {
		return Environment{}, "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Environment{}, "", err
	}
	defer tx.Rollback(ctx)
	if err := lockSingleton(ctx, tx); err != nil {
		return Environment{}, "", err
	}
	var nameTaken bool
	if err := tx.QueryRow(ctx, `SELECT exists(SELECT 1 FROM docker_environments WHERE name=$1)`, name).Scan(&nameTaken); err != nil {
		return Environment{}, "", err
	}
	if nameTaken {
		return Environment{}, "", ErrNameInUse
	}
	envID := newID()
	_, err = tx.Exec(ctx, `
		INSERT INTO docker_environments
			(id, name, runtime_mode, status, engine_version, swarm_id, swarm_state, detected_mode)
		VALUES ($1, $2, 'standalone', 'unknown', '', '', '', '')
	`, envID, name)
	if err != nil {
		return Environment{}, "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO agents (id, environment_id, name, token_hash)
		VALUES ($1, $2, $3, $4)
	`, newID(), envID, name, hashed); err != nil {
		return Environment{}, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return Environment{}, "", err
	}
	env, err := s.GetEnvironment(ctx, envID)
	if err != nil {
		return Environment{}, "", err
	}
	return env, raw, nil
}

// DeleteEnvironment removes the registration. It does not change the Docker engine.
func (s *Store) DeleteEnvironment(ctx context.Context, environmentID string) error {
	if !validID(environmentID) {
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
	var name string
	err = tx.QueryRow(ctx, `SELECT name FROM docker_environments WHERE id=$1 FOR UPDATE`, environmentID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if name == "local" {
		return ErrEnvironmentProtected
	}
	var used bool
	if err := tx.QueryRow(ctx, `
		SELECT exists(SELECT 1 FROM applications WHERE environment_id=$1)
			OR exists(SELECT 1 FROM jobs WHERE environment_id=$1)
			OR exists(SELECT 1 FROM application_volumes WHERE environment_id=$1)
	`, environmentID).Scan(&used); err != nil {
		return err
	}
	if used {
		return ErrEnvironmentInUse
	}
	if _, err := tx.Exec(ctx, `DELETE FROM docker_environments WHERE id=$1`, environmentID); err != nil {
		if isForeignKeyViolation(err) {
			return ErrEnvironmentInUse
		}
		return err
	}
	return tx.Commit(ctx)
}

// AuthenticateAgent returns the agent whose token hash matches rawToken.
func (s *Store) AuthenticateAgent(ctx context.Context, rawToken string) (AgentAuth, error) {
	if rawToken == "" {
		return AgentAuth{}, ErrNotFound
	}
	var auth AgentAuth
	err := s.pool.QueryRow(ctx, `
		SELECT id, environment_id, name FROM agents WHERE token_hash=$1
	`, hashToken(rawToken)).Scan(&auth.ID, &auth.EnvironmentID, &auth.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return AgentAuth{}, ErrNotFound
	}
	return auth, err
}

// EnsureLocalAgent stores the install token hash on the existing local agent when it is empty.
// It does not create an environment or an agent.
func (s *Store) EnsureLocalAgent(ctx context.Context, installToken string) (AgentAuth, error) {
	if installToken == "" {
		return AgentAuth{}, ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AgentAuth{}, err
	}
	defer tx.Rollback(ctx)
	if err := lockSingleton(ctx, tx); err != nil {
		return AgentAuth{}, err
	}
	auth, hash, err := localAgent(ctx, tx)
	if err != nil {
		return AgentAuth{}, err
	}
	if hash != "" && !hashEquals(installToken, hash) {
		return AgentAuth{}, ErrNotFound
	}
	if hash == "" {
		if _, err := tx.Exec(ctx, `UPDATE agents SET token_hash=$2 WHERE id=$1`, auth.ID, hashToken(installToken)); err != nil {
			return AgentAuth{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return AgentAuth{}, err
	}
	return auth, nil
}

// BootstrapLocal creates the install-target environment, or repairs its agent, then applies the report.
// A different stored token is not overwritten.
func (s *Store) BootstrapLocal(ctx context.Context, installToken string, rep EngineReport) (Environment, error) {
	if installToken == "" {
		return Environment{}, ErrNotFound
	}
	rep = normalizeReport(rep)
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
	var envID string
	err = tx.QueryRow(ctx, `SELECT id FROM docker_environments WHERE name='local' FOR UPDATE`).Scan(&envID)
	if errors.Is(err, pgx.ErrNoRows) {
		envID = newID()
		detected, status := runtime.Interpret("standalone", rep.SwarmState)
		_, err = tx.Exec(ctx, `
			INSERT INTO docker_environments
				(id, name, runtime_mode, status, engine_version, swarm_id, swarm_state, detected_mode, last_seen_at)
			VALUES ($1, 'local', 'standalone', $2, $3, $4, $5, $6, now())
		`, envID, status, rep.EngineVersion, rep.SwarmID, rep.SwarmState, detected)
		if err != nil {
			return Environment{}, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO agents (id, environment_id, name, token_hash, last_seen_at)
			VALUES ($1, $2, 'local', $3, now())
		`, newID(), envID, hashToken(installToken)); err != nil {
			return Environment{}, err
		}
	} else if err != nil {
		return Environment{}, err
	} else if err := repairLocalAgent(ctx, tx, envID, installToken); err != nil {
		return Environment{}, err
	} else if err := updateEnvironmentReport(ctx, tx, envID, rep); err != nil {
		return Environment{}, err
	}
	if rep.Containers != nil {
		if err := applyObservations(ctx, tx, envID, *rep.Containers); err != nil {
			return Environment{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Environment{}, err
	}
	return s.GetEnvironment(ctx, envID)
}

// Hello refreshes the authenticated agent's environment. It does not create one.
func (s *Store) Hello(ctx context.Context, environmentID string, rep EngineReport) (Environment, error) {
	rep.Containers = nil
	return s.saveReport(ctx, environmentID, rep)
}

// Heartbeat refreshes one environment and, when containers is non-nil, its observations.
func (s *Store) Heartbeat(ctx context.Context, environmentID string, rep EngineReport) error {
	_, err := s.saveReport(ctx, environmentID, rep)
	return err
}

func (s *Store) saveReport(ctx context.Context, environmentID string, rep EngineReport) (Environment, error) {
	if !validID(environmentID) {
		return Environment{}, ErrNotFound
	}
	rep = normalizeReport(rep)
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
	if err := updateEnvironmentReport(ctx, tx, environmentID, rep); err != nil {
		return Environment{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE agents SET last_seen_at=now() WHERE environment_id=$1`, environmentID); err != nil {
		return Environment{}, err
	}
	if rep.Containers != nil {
		if err := applyObservations(ctx, tx, environmentID, *rep.Containers); err != nil {
			return Environment{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Environment{}, err
	}
	return s.GetEnvironment(ctx, environmentID)
}

func normalizeReport(rep EngineReport) EngineReport {
	rep.EngineVersion = clip(strings.TrimSpace(rep.EngineVersion), 80)
	rep.SwarmState = strings.ToLower(strings.TrimSpace(rep.SwarmState))
	rep.SwarmID = clip(strings.TrimSpace(rep.SwarmID), 128)
	return rep
}

func updateEnvironmentReport(ctx context.Context, tx pgx.Tx, environmentID string, rep EngineReport) error {
	var mode string
	err := tx.QueryRow(ctx, `SELECT runtime_mode FROM docker_environments WHERE id=$1 FOR UPDATE`, environmentID).Scan(&mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	detected, status := runtime.Interpret(mode, rep.SwarmState)
	tag, err := tx.Exec(ctx, `
		UPDATE docker_environments
		SET status=$2, engine_version=$3, swarm_id=$4, swarm_state=$5, detected_mode=$6, last_seen_at=now()
		WHERE id=$1
	`, environmentID, status, rep.EngineVersion, rep.SwarmID, rep.SwarmState, detected)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func repairLocalAgent(ctx context.Context, tx pgx.Tx, environmentID, installToken string) error {
	var agentID string
	var hash *string
	err := tx.QueryRow(ctx, `SELECT id, token_hash FROM agents WHERE environment_id=$1 FOR UPDATE`, environmentID).Scan(&agentID, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = tx.Exec(ctx, `
			INSERT INTO agents (id, environment_id, name, token_hash, last_seen_at)
			VALUES ($1, $2, 'local', $3, now())
		`, newID(), environmentID, hashToken(installToken))
		return err
	}
	if err != nil {
		return err
	}
	stored := ""
	if hash != nil {
		stored = *hash
	}
	if stored != "" && !hashEquals(installToken, stored) {
		return ErrNotFound
	}
	if stored == "" {
		if _, err := tx.Exec(ctx, `UPDATE agents SET token_hash=$2, last_seen_at=now() WHERE id=$1`, agentID, hashToken(installToken)); err != nil {
			return err
		}
		return nil
	}
	_, err = tx.Exec(ctx, `UPDATE agents SET last_seen_at=now() WHERE id=$1`, agentID)
	return err
}

func localAgent(ctx context.Context, tx pgx.Tx) (AgentAuth, string, error) {
	var auth AgentAuth
	var hash *string
	err := tx.QueryRow(ctx, `
		SELECT a.id, a.environment_id, a.name, a.token_hash
		FROM agents a
		JOIN docker_environments e ON e.id = a.environment_id
		WHERE e.name='local'
		FOR UPDATE OF a
	`).Scan(&auth.ID, &auth.EnvironmentID, &auth.Name, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return AgentAuth{}, "", ErrNotFound
	}
	if err != nil {
		return AgentAuth{}, "", err
	}
	if hash == nil {
		return auth, "", nil
	}
	return auth, *hash, nil
}

func hashEquals(raw, storedHash string) bool {
	if raw == "" || storedHash == "" {
		return false
	}
	got := hashToken(raw)
	if len(got) != len(storedHash) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(storedHash)) == 1
}

func healthStatus(observed, raw string) string {
	if observed != "running" {
		return "none"
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "starting", "healthy", "unhealthy":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "none"
	}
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

func applyObservations(ctx context.Context, tx pgx.Tx, environmentID string, obs []ContainerObservation) error {
	seen := make([]string, 0, len(obs))
	for _, item := range obs {
		appID, published := publishedObservation(item)
		if !published {
			continue
		}
		status := observedStatus(item.Status)
		seen = append(seen, appID)
		_, err := tx.Exec(ctx, `
			UPDATE applications
			SET container_id=$2,
			    observed_status=$3,
			    health_status=$4,
			    log_tail=CASE WHEN $5 <> '' THEN $5 ELSE log_tail END,
			    observed_at=now(),
			    updated_at=now()
			WHERE id=$1 AND environment_id=$6
		`, appID, clip(item.ID, 80), status, healthStatus(status, item.Health), tail(item.Logs, 16000), environmentID)
		if err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `
		UPDATE applications a
		SET observed_status='missing', container_id='', health_status='none', observed_at=now(), updated_at=now()
		WHERE a.environment_id=$2
		  AND NOT (a.id = ANY($1))
		  AND a.observed_status <> 'missing'
		  AND NOT EXISTS (
		    SELECT 1 FROM jobs j
		    WHERE j.application_id = a.id AND j.status IN ('queued', 'running')
		  )
	`, seen, environmentID)
	return err
}

func publishedObservation(item ContainerObservation) (string, bool) {
	name := strings.TrimPrefix(item.Name, "/")
	appID := item.ApplicationID
	if !validID(appID) {
		rest := strings.TrimPrefix(name, "docker-paas-app-")
		if validID(rest) {
			appID = rest
		} else if len(rest) > 37 && rest[36] == '-' && validID(rest[:36]) {
			return rest[:36], false
		} else {
			return "", false
		}
	}
	if name != "" && name != "docker-paas-app-"+appID {
		return appID, false
	}
	return appID, true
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

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	// ON DELETE RESTRICT is 23001. ON DELETE NO ACTION is 23503.
	return errors.As(err, &pgErr) && (pgErr.Code == "23001" || pgErr.Code == "23503")
}

package controlplane

import (
	"errors"
	"net/http"

	"docker-paas/internal/store"
)

func (s *Server) agentHello(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r.Header.Get("Authorization"))
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Agent の認証に失敗しました", "code": "unauthorized"})
		return
	}
	auth, err := s.backend.AuthenticateAgent(r.Context(), token)
	install := err != nil && errors.Is(err, store.ErrNotFound) && bearerOK(r.Header.Get("Authorization"), s.agentToken)
	if err != nil && !install {
		if !errors.Is(err, store.ErrNotFound) {
			s.writeErr(w, r, err, "/apps")
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Agent の認証に失敗しました", "code": "unauthorized"})
		return
	}
	var body struct {
		EngineVersion string `json:"engine_version"`
		SwarmState    string `json:"swarm_state"`
		SwarmID       string `json:"swarm_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	report := store.EngineReport{
		EngineVersion: body.EngineVersion,
		SwarmState:    body.SwarmState,
		SwarmID:       body.SwarmID,
	}
	var env store.Environment
	if install {
		env, err = s.backend.BootstrapLocal(r.Context(), token, report)
	} else {
		env, err = s.backend.Hello(r.Context(), auth.EnvironmentID, report)
	}
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Agent の認証に失敗しました", "code": "unauthorized"})
			return
		}
		s.writeErr(w, r, err, "/apps")
		return
	}
	writeJSON(w, http.StatusOK, env)
}

func (s *Server) agentHeartbeat(w http.ResponseWriter, r *http.Request) {
	auth, ok := s.agentAuth(w, r)
	if !ok {
		return
	}
	var body struct {
		EngineVersion string                        `json:"engine_version"`
		SwarmState    string                        `json:"swarm_state"`
		SwarmID       string                        `json:"swarm_id"`
		Containers    *[]store.ContainerObservation `json:"containers"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	err := s.backend.Heartbeat(r.Context(), auth.EnvironmentID, store.EngineReport{
		EngineVersion: body.EngineVersion,
		SwarmState:    body.SwarmState,
		SwarmID:       body.SwarmID,
		Containers:    body.Containers,
	})
	if err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) agentClaim(w http.ResponseWriter, r *http.Request) {
	auth, ok := s.agentAuth(w, r)
	if !ok {
		return
	}
	job, err := s.backend.ClaimJob(r.Context(), auth.EnvironmentID)
	if errors.Is(err, store.ErrNoJob) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) agentRuntimeConfig(w http.ResponseWriter, r *http.Request) {
	auth, ok := s.agentAuth(w, r)
	if !ok {
		return
	}
	cfg, err := s.backend.RuntimeConfig(r.Context(), auth.EnvironmentID, r.PathValue("id"))
	if err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) agentResult(w http.ResponseWriter, r *http.Request) {
	auth, ok := s.agentAuth(w, r)
	if !ok {
		return
	}
	var result store.JobResult
	if err := decodeJSON(w, r, &result); err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	if err := s.backend.FinishJob(r.Context(), auth.EnvironmentID, r.PathValue("id"), result); err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	if job, jobErr := s.backend.GetJob(r.Context(), r.PathValue("id")); jobErr == nil {
		outcome := "failed"
		if job.Status == "succeeded" {
			outcome = "succeeded"
		}
		switch job.Type {
		case "restore":
			name := ""
			if job.ApplicationID != "" {
				name = s.applicationAuditName(r, job.ApplicationID)
			}
			s.audit(r, "restore.finish", "application", job.ApplicationID, name, outcome)
		case "backup":
			if job.ApplicationID == "" {
				s.audit(r, "backup.finish", "system", "system", "system", outcome)
			} else {
				s.audit(r, "backup.finish", "application", job.ApplicationID, s.applicationAuditName(r, job.ApplicationID), outcome)
			}
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

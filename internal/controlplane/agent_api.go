package controlplane

import (
	"errors"
	"net/http"

	"docker-paas/internal/store"
)

func (s *Server) agentHello(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgent(w, r) {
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
	env, err := s.backend.Hello(r.Context(), store.EngineReport{
		EngineVersion: body.EngineVersion,
		SwarmState:    body.SwarmState,
		SwarmID:       body.SwarmID,
	})
	if err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	writeJSON(w, http.StatusOK, env)
}

func (s *Server) agentHeartbeat(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgent(w, r) {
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
	err := s.backend.Heartbeat(r.Context(), store.EngineReport{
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
	if !s.requireAgent(w, r) {
		return
	}
	job, err := s.backend.ClaimJob(r.Context())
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

func (s *Server) agentResult(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgent(w, r) {
		return
	}
	var result store.JobResult
	if err := decodeJSON(w, r, &result); err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	if err := s.backend.FinishJob(r.Context(), r.PathValue("id"), result); err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

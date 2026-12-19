package controlplane

import (
	"net/http"

	"docker-paas/internal/runtime"
	"docker-paas/internal/store"
)

func (s *Server) createEnvironment(w http.ResponseWriter, r *http.Request) {
	if isForm(r) {
		s.writeErr(w, r, store.ErrInvalid, "/environments/new")
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		s.writeErr(w, r, err, "/environments/new")
		return
	}
	env, token, err := s.backend.CreateEnvironment(r.Context(), body.Name)
	if err != nil {
		s.audit(r, "environment.create", "environment", "", body.Name, "failed")
		s.writeErr(w, r, err, "/environments/new")
		return
	}
	s.audit(r, "environment.create", "environment", env.ID, env.Name, "succeeded")
	env.Capabilities = runtime.CapabilityFor(env.Fresh, env.Status, env.RuntimeMode, env.DetectedMode)
	writeJSON(w, http.StatusCreated, struct {
		Environment store.Environment `json:"environment"`
		AgentToken  string            `json:"agent_token"`
	}{Environment: env, AgentToken: token})
}

func (s *Server) getEnvironment(w http.ResponseWriter, r *http.Request) {
	env, err := s.backend.GetEnvironment(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeErr(w, r, err, "/environments")
		return
	}
	env.Capabilities = runtime.CapabilityFor(env.Fresh, env.Status, env.RuntimeMode, env.DetectedMode)
	writeJSON(w, http.StatusOK, env)
}

func (s *Server) deleteEnvironment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := ""
	if env, err := s.backend.GetEnvironment(r.Context(), id); err == nil {
		name = env.Name
	}
	if err := s.backend.DeleteEnvironment(r.Context(), id); err != nil {
		s.audit(r, "environment.delete", "environment", id, name, "failed")
		s.writeErr(w, r, err, "/environments")
		return
	}
	s.audit(r, "environment.delete", "environment", id, name, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/environments", http.StatusSeeOther)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

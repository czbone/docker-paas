package controlplane

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"docker-paas/internal/store"
	"docker-paas/internal/validate"
)

func (s *Server) addApplicationHostname(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	hostname, err := readHostname(w, r)
	if err != nil {
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	change, err := s.backend.AddApplicationHostname(r.Context(), id, hostname)
	if err != nil {
		s.audit(r, "application.hostname.add", "application", id, hostname, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	s.audit(r, "application.hostname.add", "application", id, hostname, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+id, http.StatusSeeOther)
		return
	}
	if change.Job != nil {
		writeJSON(w, http.StatusAccepted, map[string]any{"job": change.Job})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hostnames": change.Hostnames})
}

func (s *Server) deleteApplicationHostname(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	hostname := pathHostname(r)
	change, err := s.backend.DeleteApplicationHostname(r.Context(), id, hostname)
	if err != nil {
		s.audit(r, "application.hostname.delete", "application", id, hostname, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	s.audit(r, "application.hostname.delete", "application", id, hostname, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+id, http.StatusSeeOther)
		return
	}
	if change.Job != nil {
		writeJSON(w, http.StatusAccepted, map[string]any{"job": change.Job})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hostnames": change.Hostnames})
}

func (s *Server) listAdminHostnames(w http.ResponseWriter, r *http.Request) {
	hostnames, err := s.backend.ListAdminHostnames(r.Context())
	if err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hostnames": hostnames})
}

func (s *Server) addAdminHostname(w http.ResponseWriter, r *http.Request) {
	hostname, err := readHostname(w, r)
	if err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	hostname, err = validate.NormalizeHostname(hostname)
	if err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	current, err := s.backend.ListAdminHostnames(r.Context())
	if err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	previous, err := readAdminRoutes(s.traefikDir)
	if err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	next := append(append([]string{}, current...), hostname)
	if err := writeAdminRoutes(s.traefikDir, s.uiURL, s.certResolver, next); err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	hostnames, err := s.backend.AddAdminHostname(r.Context(), hostname)
	if err != nil {
		_ = restoreAdminRoutes(s.traefikDir, previous)
		s.audit(r, "admin.hostname.add", "admin", "", hostname, "failed")
		s.writeErr(w, r, err, "/settings")
		return
	}
	s.audit(r, "admin.hostname.add", "admin", "", hostname, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"hostnames": hostnames})
}

func (s *Server) deleteAdminHostname(w http.ResponseWriter, r *http.Request) {
	hostname := pathHostname(r)
	current, err := s.backend.ListAdminHostnames(r.Context())
	if err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	previous, err := readAdminRoutes(s.traefikDir)
	if err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	next := make([]string, 0, len(current))
	found := false
	normalized := strings.ToLower(strings.TrimSpace(hostname))
	for _, item := range current {
		if item == normalized {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		s.writeErr(w, r, store.ErrNotFound, "/settings")
		return
	}
	if err := writeAdminRoutes(s.traefikDir, s.uiURL, s.certResolver, next); err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	if err := s.backend.DeleteAdminHostname(r.Context(), hostname); err != nil {
		_ = restoreAdminRoutes(s.traefikDir, previous)
		s.audit(r, "admin.hostname.delete", "admin", "", hostname, "failed")
		s.writeErr(w, r, err, "/settings")
		return
	}
	s.audit(r, "admin.hostname.delete", "admin", "", hostname, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SyncAdminRoutes writes the current management hostnames to the Traefik file.
func (s *Server) SyncAdminRoutes(ctx context.Context) error {
	hostnames, err := s.backend.ListAdminHostnames(ctx)
	if err != nil {
		return err
	}
	return writeAdminRoutes(s.traefikDir, s.uiURL, s.certResolver, hostnames)
}

func readHostname(w http.ResponseWriter, r *http.Request) (string, error) {
	if isForm(r) {
		if err := r.ParseForm(); err != nil {
			return "", err
		}
		return r.PostFormValue("hostname"), nil
	}
	var body struct {
		Hostname string `json:"hostname"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return "", err
	}
	return body.Hostname, nil
}

func pathHostname(r *http.Request) string {
	raw := r.PathValue("hostname")
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return raw
	}
	return decoded
}

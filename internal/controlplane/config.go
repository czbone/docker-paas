package controlplane

import (
	"net/http"
	"strings"

	"docker-paas/internal/validate"
)

func (s *Server) updateConfig(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := s.applicationAuditName(r, id)
	in, err := readConfigInput(w, r)
	if err != nil {
		s.audit(r, "application.config", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	change, err := s.backend.UpdateConfig(r.Context(), id, in)
	if err != nil {
		s.audit(r, "application.config", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	action := "application.config"
	if change.Job != nil {
		action = "application.configure"
	}
	s.audit(r, action, "application", id, name, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+id, http.StatusSeeOther)
		return
	}
	if change.Job != nil {
		writeJSON(w, http.StatusAccepted, map[string]any{"job": change.Job})
		return
	}
	writeJSON(w, http.StatusOK, change.Config)
}

func (s *Server) listVolumes(w http.ResponseWriter, r *http.Request) {
	items, err := s.backend.ListVolumes(r.Context())
	if err != nil {
		s.writeErr(w, r, err, "/volumes")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) deleteVolume(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	volName := s.volumeAuditName(r, id)
	job, vol, err := s.backend.DeleteVolume(r.Context(), id)
	if err != nil {
		s.audit(r, "volume.delete", "volume", id, volName, "failed")
		s.writeErr(w, r, err, "/volumes")
		return
	}
	s.audit(r, "volume.delete", "volume", vol.ID, vol.Name, "succeeded")
	if isForm(r) {
		if vol.ApplicationID != nil && *vol.ApplicationID != "" {
			http.Redirect(w, r, "/apps/"+*vol.ApplicationID, http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/volumes", http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (s *Server) listAuditLogs(w http.ResponseWriter, r *http.Request) {
	items, err := s.backend.ListAuditLogs(r.Context())
	if err != nil {
		s.writeErr(w, r, err, "/audit")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) audit(r *http.Request, action, targetType, targetID, targetName, result string) {
	_ = s.backend.RecordAudit(r.Context(), action, targetType, targetID, targetName, result)
}

func (s *Server) applicationAuditName(r *http.Request, id string) string {
	detail, err := s.backend.GetApplication(r.Context(), id)
	if err != nil {
		return ""
	}
	return detail.Application.Name
}

func (s *Server) volumeAuditName(r *http.Request, id string) string {
	items, err := s.backend.ListVolumes(r.Context())
	if err != nil {
		return ""
	}
	for _, item := range items {
		if item.ID == id {
			return item.Name
		}
	}
	return ""
}

func readConfigInput(w http.ResponseWriter, r *http.Request) (validate.ConfigInput, error) {
	var in validate.ConfigInput
	if isForm(r) {
		if err := r.ParseForm(); err != nil {
			return in, err
		}
		mem, err := validate.ParseMemoryMiB(r.PostFormValue("memory_limit_mib"))
		if err != nil {
			return in, err
		}
		in = validate.ConfigInput{
			CPULimit:       r.PostFormValue("cpu_limit"),
			MemoryLimitMiB: mem,
			Volumes:        parseVolumeLines(r.PostFormValue("volumes")),
			Env:            parseEnvLines(r.PostFormValue("env")),
			Secrets:        parseSecretLines(r.PostFormValue("secrets")),
		}
		return in, nil
	}
	var body struct {
		CPULimit       string                 `json:"cpu_limit"`
		MemoryLimitMiB *int                   `json:"memory_limit_mib"`
		Volumes        []validate.VolumeMount `json:"volumes"`
		Env            []validate.EnvVar      `json:"env"`
		Secrets        []validate.SecretInput `json:"secrets"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return in, err
	}
	return validate.ConfigInput{
		CPULimit:       body.CPULimit,
		MemoryLimitMiB: body.MemoryLimitMiB,
		Volumes:        body.Volumes,
		Env:            body.Env,
		Secrets:        body.Secrets,
	}, nil
}

func parseVolumeLines(raw string) []validate.VolumeMount {
	out := []validate.VolumeMount{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 3)
		item := validate.VolumeMount{}
		if len(parts) > 0 {
			item.Name = strings.TrimSpace(parts[0])
		}
		if len(parts) > 1 {
			item.Path = strings.TrimSpace(parts[1])
		}
		if len(parts) > 2 {
			item.Service = strings.TrimSpace(parts[2])
		}
		out = append(out, item)
	}
	return out
}

func parseEnvLines(raw string) []validate.EnvVar {
	out := []validate.EnvVar{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			out = append(out, validate.EnvVar{Name: line})
			continue
		}
		out = append(out, validate.EnvVar{Name: strings.TrimSpace(name), Value: value})
	}
	return out
}

func parseSecretLines(raw string) []validate.SecretInput {
	out := []validate.SecretInput{}
	for _, item := range parseEnvLines(raw) {
		out = append(out, validate.SecretInput{Name: item.Name, Value: item.Value})
	}
	return out
}

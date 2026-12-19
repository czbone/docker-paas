package controlplane

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"docker-paas/internal/runtime"
	"docker-paas/internal/store"
	"docker-paas/internal/validate"
)

func (s *Server) listEnvironments(w http.ResponseWriter, r *http.Request) {
	envs, err := s.backend.ListEnvironments(r.Context())
	if err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	for i := range envs {
		envs[i].Capabilities = runtime.CapabilityFor(envs[i].Fresh, envs[i].Status, envs[i].RuntimeMode, envs[i].DetectedMode)
	}
	writeJSON(w, http.StatusOK, envs)
}

func (s *Server) listApplications(w http.ResponseWriter, r *http.Request) {
	apps, err := s.backend.ListApplications(r.Context())
	if err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	writeJSON(w, http.StatusOK, apps)
}

func (s *Server) createApplication(w http.ResponseWriter, r *http.Request) {
	in, err := readAppInput(w, r)
	if err != nil {
		s.writeErr(w, r, err, newAppFormPath(r))
		return
	}
	app, dep, job, err := s.backend.CreateApplication(r.Context(), in)
	if err != nil {
		s.audit(r, "application.create", "application", "", in.Name, "failed")
		s.writeErr(w, r, err, newAppFormPath(r))
		return
	}
	s.audit(r, "application.create", "application", app.ID, app.Name, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+app.ID, http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"application": app, "deployment": dep, "job": job})
}

func (s *Server) getApplication(w http.ResponseWriter, r *http.Request) {
	detail, err := s.backend.GetApplication(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) redeploy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := s.applicationAuditName(r, id)
	app, dep, job, err := s.backend.Redeploy(r.Context(), id)
	if err != nil {
		s.audit(r, "application.deploy", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	s.audit(r, "application.deploy", "application", app.ID, app.Name, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+id, http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"application": app, "deployment": dep, "job": job})
}

func (s *Server) rollback(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := s.applicationAuditName(r, id)
	app, dep, job, err := s.backend.Rollback(r.Context(), id)
	if err != nil {
		s.audit(r, "application.rollback", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	s.audit(r, "application.rollback", "application", app.ID, app.Name, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+id, http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"application": app, "deployment": dep, "job": job})
}

func (s *Server) stopApplication(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := s.applicationAuditName(r, id)
	job, err := s.backend.StopApplication(r.Context(), id)
	if err != nil {
		s.audit(r, "application.stop", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	s.audit(r, "application.stop", "application", id, name, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+id, http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (s *Server) deleteApplication(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := s.applicationAuditName(r, id)
	job, err := s.backend.DeleteApplication(r.Context(), id)
	if err != nil {
		s.audit(r, "application.delete", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	s.audit(r, "application.delete", "application", id, name, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+id, http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (s *Server) logs(w http.ResponseWriter, r *http.Request) {
	view, err := s.backend.Logs(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) getDeployment(w http.ResponseWriter, r *http.Request) {
	dep, err := s.backend.GetDeployment(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	writeJSON(w, http.StatusOK, dep)
}

func newAppFormPath(r *http.Request) string {
	if !isForm(r) {
		return "/apps/new"
	}
	q := url.Values{}
	for _, key := range []string{"name", "repo_url", "branch", "dockerfile_path", "compose_path", "published_service", "runtime", "host_port", "container_port", "environment_id", "cpu_limit", "memory_limit_mib", "volumes", "env"} {
		q.Set(key, r.PostFormValue(key))
	}
	return "/apps/new?" + q.Encode()
}

func readAppInput(w http.ResponseWriter, r *http.Request) (store.AppInput, error) {
	var in store.AppInput
	if isForm(r) {
		if err := r.ParseForm(); err != nil {
			return in, err
		}
		host, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue("host_port")))
		container, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue("container_port")))
		mem, err := validate.ParseMemoryMiB(r.PostFormValue("memory_limit_mib"))
		if err != nil {
			return in, err
		}
		in = store.AppInput{
			Name:             r.PostFormValue("name"),
			RepoURL:          r.PostFormValue("repo_url"),
			Branch:           r.PostFormValue("branch"),
			DockerfilePath:   r.PostFormValue("dockerfile_path"),
			HostPort:         host,
			ContainerPort:    container,
			EnvironmentID:    strings.TrimSpace(r.PostFormValue("environment_id")),
			Runtime:          r.PostFormValue("runtime"),
			ComposePath:      r.PostFormValue("compose_path"),
			PublishedService: r.PostFormValue("published_service"),
			CPULimit:         r.PostFormValue("cpu_limit"),
			MemoryLimitMiB:   mem,
			Volumes:          parseVolumeLines(r.PostFormValue("volumes")),
			Env:              parseEnvLines(r.PostFormValue("env")),
			Secrets:          parseSecretLines(r.PostFormValue("secrets")),
		}
	} else {
		var body struct {
			Name             string                 `json:"name"`
			RepoURL          string                 `json:"repo_url"`
			Branch           string                 `json:"branch"`
			DockerfilePath   string                 `json:"dockerfile_path"`
			HostPort         int                    `json:"host_port"`
			ContainerPort    int                    `json:"container_port"`
			EnvironmentID    string                 `json:"environment_id"`
			Runtime          string                 `json:"runtime"`
			ComposePath      string                 `json:"compose_path"`
			PublishedService string                 `json:"published_service"`
			CPULimit         string                 `json:"cpu_limit"`
			MemoryLimitMiB   *int                   `json:"memory_limit_mib"`
			Volumes          []validate.VolumeMount `json:"volumes"`
			Env              []validate.EnvVar      `json:"env"`
			Secrets          []validate.SecretInput `json:"secrets"`
		}
		if err := decodeJSON(w, r, &body); err != nil {
			return in, err
		}
		in = store.AppInput{
			Name:             body.Name,
			RepoURL:          body.RepoURL,
			Branch:           body.Branch,
			DockerfilePath:   body.DockerfilePath,
			HostPort:         body.HostPort,
			ContainerPort:    body.ContainerPort,
			EnvironmentID:    body.EnvironmentID,
			Runtime:          body.Runtime,
			ComposePath:      body.ComposePath,
			PublishedService: body.PublishedService,
			CPULimit:         body.CPULimit,
			MemoryLimitMiB:   body.MemoryLimitMiB,
			Volumes:          body.Volumes,
			Env:              body.Env,
			Secrets:          body.Secrets,
		}
	}
	return validate.NormalizeApp(in)
}

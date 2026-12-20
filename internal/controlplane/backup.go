package controlplane

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"

	"docker-paas/internal/store"
	"docker-paas/internal/validate"
)

func (s *Server) getBackupDestination(w http.ResponseWriter, r *http.Request) {
	item, err := s.backend.GetBackupDestination(r.Context())
	if err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) putBackupDestination(w http.ResponseWriter, r *http.Request) {
	in, err := readDestinationInput(w, r)
	if err != nil {
		s.audit(r, "backup.destination", "system", "backup", "backup", "failed")
		s.writeErr(w, r, err, "/settings")
		return
	}
	if err := s.backend.SaveBackupDestinationDraft(r.Context(), in); err != nil {
		s.audit(r, "backup.destination", "system", "backup", "backup", "failed")
		s.writeErr(w, r, err, "/settings")
		return
	}
	s.audit(r, "backup.destination", "system", "backup", "backup", "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pending": true})
}

func (s *Server) testBackupDestination(w http.ResponseWriter, r *http.Request) {
	pending, err := s.backend.PendingBackupSecrets(r.Context())
	if err != nil {
		s.audit(r, "backup.destination", "system", "backup", "backup", "failed")
		s.writeErr(w, r, err, "/settings")
		return
	}
	if err := s.tester.Test(r.Context(), pending); err != nil {
		s.audit(r, "backup.destination", "system", "backup", "backup", "failed")
		s.writeErr(w, r, store.ErrInvalid, "/settings")
		return
	}
	item, err := s.backend.ConfirmBackupDestination(r.Context())
	if err != nil {
		s.audit(r, "backup.destination", "system", "backup", "backup", "failed")
		s.writeErr(w, r, err, "/settings")
		return
	}
	s.audit(r, "backup.destination", "system", "backup", "backup", "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) startSystemBackup(w http.ResponseWriter, r *http.Request) {
	job, err := s.backend.StartSystemBackup(r.Context())
	if err != nil {
		s.audit(r, "backup.start", "system", "system", "system", "failed")
		s.writeErr(w, r, err, "/settings")
		return
	}
	s.audit(r, "backup.start", "system", "system", "system", "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/settings", http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (s *Server) listBackups(w http.ResponseWriter, r *http.Request) {
	items, err := s.backend.ListBackupSnapshots(r.Context(), "")
	if err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) getBackupSettings(w http.ResponseWriter, r *http.Request) {
	item, err := s.backend.GetBackupSettings(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeErr(w, r, err, "/apps/"+r.PathValue("id"))
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) putBackupSettings(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := s.applicationAuditName(r, id)
	in, err := readBackupSettings(w, r)
	if err != nil {
		s.audit(r, "backup.settings", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	item, err := s.backend.SaveBackupSettings(r.Context(), id, in)
	if err != nil {
		s.audit(r, "backup.settings", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	s.audit(r, "backup.settings", "application", id, name, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+id, http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) startApplicationBackup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := s.applicationAuditName(r, id)
	job, err := s.backend.StartApplicationBackup(r.Context(), id)
	if err != nil {
		s.audit(r, "backup.start", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	s.audit(r, "backup.start", "application", id, name, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+id, http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request) {
	items, err := s.backend.ListBackupSnapshots(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeErr(w, r, err, "/apps/"+r.PathValue("id"))
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) previewRestore(w http.ResponseWriter, r *http.Request) {
	in, err := readRestoreInput(w, r)
	if err != nil {
		s.writeErr(w, r, err, "/apps/"+r.PathValue("id"))
		return
	}
	item, err := s.backend.PreviewRestore(r.Context(), r.PathValue("id"), in)
	if err != nil {
		s.writeErr(w, r, err, "/apps/"+r.PathValue("id"))
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) startRestore(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := s.applicationAuditName(r, id)
	in, err := readRestoreInput(w, r)
	if err != nil {
		s.audit(r, "restore.start", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	job, err := s.backend.StartRestore(r.Context(), id, in)
	if err != nil {
		s.audit(r, "restore.start", "application", id, name, "failed")
		s.writeErr(w, r, err, "/apps/"+id)
		return
	}
	s.audit(r, "restore.start", "application", id, name, "succeeded")
	if isForm(r) {
		http.Redirect(w, r, "/apps/"+id, http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
}

func (s *Server) getProtection(w http.ResponseWriter, r *http.Request) {
	item, err := s.backend.GetProtectionStatus(r.Context())
	if err != nil {
		s.writeErr(w, r, err, "/settings")
		return
	}
	if s.protectionPath != "" {
		if raw, readErr := os.ReadFile(s.protectionPath); readErr == nil {
			var file store.ProtectionStatus
			if json.Unmarshal(raw, &file) == nil && file.HTTPHTTPS != "" {
				item = file
				_ = s.backend.SaveProtectionStatus(r.Context(), file)
			}
		}
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) agentBackupConfig(w http.ResponseWriter, r *http.Request) {
	auth, ok := s.agentAuth(w, r)
	if !ok {
		return
	}
	cfg, err := s.backend.BackupConfig(r.Context(), auth.EnvironmentID, r.PathValue("id"))
	if err != nil {
		s.writeErr(w, r, err, "/apps")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func readDestinationInput(w http.ResponseWriter, r *http.Request) (validate.DestinationInput, error) {
	if isForm(r) {
		if err := r.ParseForm(); err != nil {
			return validate.DestinationInput{}, err
		}
		return validate.DestinationInput{
			Endpoint:       r.PostFormValue("endpoint"),
			Bucket:         r.PostFormValue("bucket"),
			Prefix:         r.PostFormValue("prefix"),
			Region:         r.PostFormValue("region"),
			AccessKey:      r.PostFormValue("access_key"),
			SecretKey:      r.PostFormValue("secret_key"),
			ResticPassword: r.PostFormValue("restic_password"),
		}, nil
	}
	var body validate.DestinationInput
	if err := decodeJSON(w, r, &body); err != nil {
		return validate.DestinationInput{}, err
	}
	return body, nil
}

func readBackupSettings(w http.ResponseWriter, r *http.Request) (validate.BackupSettingsInput, error) {
	if isForm(r) {
		if err := r.ParseForm(); err != nil {
			return validate.BackupSettingsInput{}, err
		}
		var timeout *int
		if raw := strings.TrimSpace(r.PostFormValue("custom_timeout_sec")); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil {
				return validate.BackupSettingsInput{}, store.ErrInvalid
			}
			timeout = &n
		}
		return validate.BackupSettingsInput{
			Directories:      splitLines(r.PostFormValue("directories")),
			DirectoryMode:    r.PostFormValue("directory_mode"),
			DatabaseEnabled:  r.PostFormValue("database_enabled") == "true" || r.PostFormValue("database_enabled") == "on",
			DatabaseService:  r.PostFormValue("database_service"),
			DatabaseKind:     r.PostFormValue("database_kind"),
			DatabaseMode:     r.PostFormValue("database_mode"),
			DatabaseDataPath: r.PostFormValue("database_data_path"),
			CustomExecutable: r.PostFormValue("custom_executable"),
			CustomArgs:       splitLines(r.PostFormValue("custom_args")),
			CustomOutput:     r.PostFormValue("custom_output"),
			CustomTimeoutSec: timeout,
			StopScope:        r.PostFormValue("stop_scope"),
		}, nil
	}
	var body validate.BackupSettingsInput
	if err := decodeJSON(w, r, &body); err != nil {
		return validate.BackupSettingsInput{}, err
	}
	return body, nil
}

func readRestoreInput(w http.ResponseWriter, r *http.Request) (validate.RestoreInput, error) {
	if isForm(r) {
		if err := r.ParseForm(); err != nil {
			return validate.RestoreInput{}, err
		}
		return validate.RestoreInput{
			SnapshotID: r.PostFormValue("snapshot_id"),
			Units:      r.Form["units"],
			Confirm:    r.PostFormValue("confirm") == "true" || r.PostFormValue("confirm") == "on",
		}, nil
	}
	var body validate.RestoreInput
	if err := decodeJSON(w, r, &body); err != nil {
		return validate.RestoreInput{}, err
	}
	return body, nil
}

func splitLines(raw string) []string {
	out := []string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

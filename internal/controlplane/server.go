package controlplane

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"docker-paas/internal/backup"
	"docker-paas/internal/store"
	"docker-paas/internal/validate"
)

type contextKey int

const userKey contextKey = 1

const sessionCookie = "docker_paas_session"

// Backend is the persistence used by the HTTP API.
type Backend interface {
	Ping(ctx context.Context) error
	CreateSession(ctx context.Context, email, password string) (string, store.User, error)
	DeleteSession(ctx context.Context, rawToken string) error
	UserBySession(ctx context.Context, rawToken string) (store.User, error)
	ListEnvironments(ctx context.Context) ([]store.Environment, error)
	GetEnvironment(ctx context.Context, id string) (store.Environment, error)
	CreateEnvironment(ctx context.Context, name string) (store.Environment, string, error)
	DeleteEnvironment(ctx context.Context, id string) error
	CreateApplication(ctx context.Context, in store.AppInput) (store.Application, store.Deployment, store.Job, error)
	ListApplications(ctx context.Context) ([]store.Application, error)
	GetApplication(ctx context.Context, id string) (store.ApplicationDetail, error)
	Redeploy(ctx context.Context, id string) (store.Application, store.Deployment, store.Job, error)
	Rollback(ctx context.Context, id string) (store.Application, store.Deployment, store.Job, error)
	StopApplication(ctx context.Context, id string) (store.Job, error)
	DeleteApplication(ctx context.Context, id string) (store.Job, error)
	GetDeployment(ctx context.Context, id string) (store.Deployment, error)
	Logs(ctx context.Context, id string) (store.LogView, error)
	AddApplicationHostname(ctx context.Context, id, hostname string) (store.HostnameChange, error)
	DeleteApplicationHostname(ctx context.Context, id, hostname string) (store.HostnameChange, error)
	ListAdminHostnames(ctx context.Context) ([]string, error)
	AddAdminHostname(ctx context.Context, hostname string) ([]string, error)
	DeleteAdminHostname(ctx context.Context, hostname string) error
	UpdateConfig(ctx context.Context, id string, in validate.ConfigInput) (store.ConfigChange, error)
	ListVolumes(ctx context.Context) ([]store.Volume, error)
	DeleteVolume(ctx context.Context, id string) (store.Job, store.Volume, error)
	ListAuditLogs(ctx context.Context) ([]store.AuditLog, error)
	RecordAudit(ctx context.Context, action, targetType, targetID, targetName, result string) error
	RuntimeConfig(ctx context.Context, environmentID, jobID string) (store.RuntimeConfig, error)
	GetBackupDestination(ctx context.Context) (store.BackupDestination, error)
	SaveBackupDestinationDraft(ctx context.Context, in validate.DestinationInput) error
	PendingBackupSecrets(ctx context.Context) (validate.DestinationInput, error)
	ConfirmBackupDestination(ctx context.Context) (store.BackupDestination, error)
	GetBackupSettings(ctx context.Context, appID string) (store.BackupSettings, error)
	SaveBackupSettings(ctx context.Context, appID string, in validate.BackupSettingsInput) (store.BackupSettings, error)
	StartSystemBackup(ctx context.Context) (store.Job, error)
	StartApplicationBackup(ctx context.Context, appID string) (store.Job, error)
	ListBackupSnapshots(ctx context.Context, appID string) ([]store.BackupSnapshot, error)
	PreviewRestore(ctx context.Context, appID string, in validate.RestoreInput) (store.RestorePreview, error)
	StartRestore(ctx context.Context, appID string, in validate.RestoreInput) (store.Job, error)
	BackupConfig(ctx context.Context, environmentID, jobID string) (store.BackupConfig, error)
	GetProtectionStatus(ctx context.Context) (store.ProtectionStatus, error)
	SaveProtectionStatus(ctx context.Context, item store.ProtectionStatus) error
	Hello(ctx context.Context, environmentID string, rep store.EngineReport) (store.Environment, error)
	Heartbeat(ctx context.Context, environmentID string, rep store.EngineReport) error
	ClaimJob(ctx context.Context, environmentID string) (store.Job, error)
	GetJob(ctx context.Context, id string) (store.Job, error)
	FinishJob(ctx context.Context, environmentID, id string, res store.JobResult) error
	AuthenticateAgent(ctx context.Context, rawToken string) (store.AgentAuth, error)
	EnsureLocalAgent(ctx context.Context, installToken string) (store.AgentAuth, error)
	BootstrapLocal(ctx context.Context, installToken string, rep store.EngineReport) (store.Environment, error)
}

// Server is the control plane HTTP API.
type Server struct {
	backend        Backend
	agentToken     string
	traefikDir     string
	certResolver   string
	uiURL          string
	tester         backup.Tester
	protectionPath string
}

// New returns an API server.
func New(backend Backend, agentToken string) *Server {
	return &Server{backend: backend, agentToken: agentToken, uiURL: "http://ui:8000", tester: backup.S3Tester{}}
}

// SetBackupTester replaces the destination connection tester.
func (s *Server) SetBackupTester(tester backup.Tester) {
	if tester != nil {
		s.tester = tester
	}
}

// SetProtectionPath records the CrowdSec status file.
func (s *Server) SetProtectionPath(path string) {
	s.protectionPath = path
}

// SetProxy configures Traefik file updates for management hostnames.
func (s *Server) SetProxy(dir, certResolver, uiURL string) {
	s.traefikDir = dir
	s.certResolver = certResolver
	if uiURL != "" {
		s.uiURL = uiURL
	}
}

// Routes returns the HTTP handler.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /api/v1/login", s.login)
	mux.HandleFunc("POST /api/v1/logout", s.logout)
	mux.HandleFunc("GET /api/v1/me", s.requireUser(s.me))
	mux.HandleFunc("GET /api/v1/docker-environments", s.requireUser(s.listEnvironments))
	mux.HandleFunc("GET /api/v1/platform-environments", s.requireUser(s.listEnvironments))
	mux.HandleFunc("POST /api/v1/platform-environments", s.requireUser(s.createEnvironment))
	mux.HandleFunc("GET /api/v1/platform-environments/{id}", s.requireUser(s.getEnvironment))
	mux.HandleFunc("DELETE /api/v1/platform-environments/{id}", s.requireUser(s.deleteEnvironment))
	mux.HandleFunc("POST /api/v1/platform-environments/{id}/delete", s.requireUser(s.deleteEnvironment))
	mux.HandleFunc("GET /api/v1/applications", s.requireUser(s.listApplications))
	mux.HandleFunc("POST /api/v1/applications", s.requireUser(s.createApplication))
	mux.HandleFunc("GET /api/v1/applications/{id}", s.requireUser(s.getApplication))
	mux.HandleFunc("POST /api/v1/applications/{id}/deployments", s.requireUser(s.redeploy))
	mux.HandleFunc("POST /api/v1/applications/{id}/rollback", s.requireUser(s.rollback))
	mux.HandleFunc("POST /api/v1/applications/{id}/stop", s.requireUser(s.stopApplication))
	mux.HandleFunc("DELETE /api/v1/applications/{id}", s.requireUser(s.deleteApplication))
	mux.HandleFunc("POST /api/v1/applications/{id}/delete", s.requireUser(s.deleteApplication))
	mux.HandleFunc("GET /api/v1/applications/{id}/logs", s.requireUser(s.logs))
	mux.HandleFunc("POST /api/v1/applications/{id}/hostnames", s.requireUser(s.addApplicationHostname))
	mux.HandleFunc("DELETE /api/v1/applications/{id}/hostnames/{hostname}", s.requireUser(s.deleteApplicationHostname))
	mux.HandleFunc("POST /api/v1/applications/{id}/hostnames/{hostname}/delete", s.requireUser(s.deleteApplicationHostname))
	mux.HandleFunc("PUT /api/v1/applications/{id}/config", s.requireUser(s.updateConfig))
	mux.HandleFunc("POST /api/v1/applications/{id}/config", s.requireUser(s.updateConfig))
	mux.HandleFunc("GET /api/v1/volumes", s.requireUser(s.listVolumes))
	mux.HandleFunc("DELETE /api/v1/volumes/{id}", s.requireUser(s.deleteVolume))
	mux.HandleFunc("POST /api/v1/volumes/{id}/delete", s.requireUser(s.deleteVolume))
	mux.HandleFunc("GET /api/v1/audit-logs", s.requireUser(s.listAuditLogs))
	mux.HandleFunc("GET /api/v1/admin-hostnames", s.requireUser(s.listAdminHostnames))
	mux.HandleFunc("POST /api/v1/admin-hostnames", s.requireUser(s.addAdminHostname))
	mux.HandleFunc("DELETE /api/v1/admin-hostnames/{hostname}", s.requireUser(s.deleteAdminHostname))
	mux.HandleFunc("POST /api/v1/admin-hostnames/{hostname}/delete", s.requireUser(s.deleteAdminHostname))
	mux.HandleFunc("GET /api/v1/deployments/{id}", s.requireUser(s.getDeployment))
	mux.HandleFunc("GET /api/v1/backup-destination", s.requireUser(s.getBackupDestination))
	mux.HandleFunc("PUT /api/v1/backup-destination", s.requireUser(s.putBackupDestination))
	mux.HandleFunc("POST /api/v1/backup-destination", s.requireUser(s.putBackupDestination))
	mux.HandleFunc("POST /api/v1/backup-destination/test", s.requireUser(s.testBackupDestination))
	mux.HandleFunc("POST /api/v1/system-backups", s.requireUser(s.startSystemBackup))
	mux.HandleFunc("GET /api/v1/backups", s.requireUser(s.listBackups))
	mux.HandleFunc("GET /api/v1/applications/{id}/backup-settings", s.requireUser(s.getBackupSettings))
	mux.HandleFunc("PUT /api/v1/applications/{id}/backup-settings", s.requireUser(s.putBackupSettings))
	mux.HandleFunc("POST /api/v1/applications/{id}/backup-settings", s.requireUser(s.putBackupSettings))
	mux.HandleFunc("POST /api/v1/applications/{id}/backups", s.requireUser(s.startApplicationBackup))
	mux.HandleFunc("GET /api/v1/applications/{id}/snapshots", s.requireUser(s.listSnapshots))
	mux.HandleFunc("POST /api/v1/applications/{id}/restore-preview", s.requireUser(s.previewRestore))
	mux.HandleFunc("POST /api/v1/applications/{id}/restores", s.requireUser(s.startRestore))
	mux.HandleFunc("GET /api/v1/protection", s.requireUser(s.getProtection))
	mux.HandleFunc("POST /api/v1/agent/hello", s.agentHello)
	mux.HandleFunc("POST /api/v1/agent/heartbeat", s.agentHeartbeat)
	mux.HandleFunc("GET /api/v1/agent/jobs", s.agentClaim)
	mux.HandleFunc("GET /api/v1/agent/jobs/{id}/runtime-config", s.agentRuntimeConfig)
	mux.HandleFunc("GET /api/v1/agent/jobs/{id}/backup-config", s.agentBackupConfig)
	mux.HandleFunc("POST /api/v1/agent/jobs/{id}/result", s.agentResult)
	return logRequests(recoverPanics(mux))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.backend.Ping(r.Context()); err != nil {
		log.Printf("health: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := s.userFromRequest(r)
		if err != nil {
			if isForm(r) {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "ログインが必要です", "code": "unauthorized"})
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey, user)))
	}
}

func (s *Server) userFromRequest(r *http.Request) (store.User, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return store.User{}, store.ErrNotFound
	}
	return s.backend.UserBySession(r.Context(), cookie.Value)
}

func bearerToken(header string) string {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || header[:len(prefix)] != prefix {
		return ""
	}
	return header[len(prefix):]
}

func (s *Server) agentAuth(w http.ResponseWriter, r *http.Request) (store.AgentAuth, bool) {
	token := bearerToken(r.Header.Get("Authorization"))
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Agent の認証に失敗しました", "code": "unauthorized"})
		return store.AgentAuth{}, false
	}
	auth, err := s.backend.AuthenticateAgent(r.Context(), token)
	if err == nil {
		return auth, true
	}
	if errors.Is(err, store.ErrNotFound) && bearerOK(r.Header.Get("Authorization"), s.agentToken) {
		auth, err = s.backend.EnsureLocalAgent(r.Context(), token)
		if err == nil {
			return auth, true
		}
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.writeErr(w, r, err, "/apps")
		return store.AgentAuth{}, false
	}
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Agent の認証に失敗しました", "code": "unauthorized"})
	return store.AgentAuth{}, false
}

func (s *Server) writeErr(w http.ResponseWriter, r *http.Request, err error, formPath string) {
	code := "error"
	status := http.StatusInternalServerError
	msg := "処理に失敗しました"
	switch {
	case errors.Is(err, store.ErrCredentials):
		status = http.StatusUnauthorized
		code = "credentials"
		msg = "メールアドレスまたはパスワードが違います"
	case errors.Is(err, store.ErrAgentOffline):
		status = http.StatusConflict
		code = "agent_offline"
		msg = "Agent が接続されていません"
	case errors.Is(err, store.ErrModeMismatch):
		status = http.StatusConflict
		code = "mode_mismatch"
		msg = "実行方式が一致しないため操作できません"
	case errors.Is(err, store.ErrPortInUse):
		status = http.StatusConflict
		code = "port_in_use"
		msg = "そのホストポートは使用されています"
	case errors.Is(err, store.ErrJobActive):
		status = http.StatusConflict
		code = "job_active"
		msg = "実行中の処理が終わるまで待ってください"
	case errors.Is(err, store.ErrNothingToRollback):
		status = http.StatusConflict
		code = "nothing_to_rollback"
		msg = "戻すイメージがありません"
	case errors.Is(err, store.ErrNotStopped):
		status = http.StatusConflict
		code = "not_stopped"
		msg = "停止してから削除してください"
	case errors.Is(err, store.ErrBackupNotReady):
		status = http.StatusConflict
		code = "backup_not_ready"
		msg = "バックアップ保存先が確定していません"
	case errors.Is(err, store.ErrHostnameInUse):
		status = http.StatusConflict
		code = "hostname_in_use"
		msg = "そのホスト名は使用されています"
	case errors.Is(err, store.ErrNameInUse):
		status = http.StatusConflict
		code = "name_in_use"
		msg = "その名前は使用されています"
	case errors.Is(err, store.ErrApplicationNameInUse):
		status = http.StatusConflict
		code = "application_name_in_use"
		msg = "その名前のアプリケーションは既にあります"
	case errors.Is(err, store.ErrEnvironmentProtected):
		status = http.StatusConflict
		code = "environment_protected"
		msg = "インストール先の Environment は削除できません"
	case errors.Is(err, store.ErrEnvironmentInUse):
		status = http.StatusConflict
		code = "environment_in_use"
		msg = "アプリケーションが残っている Environment は削除できません"
	case errors.Is(err, store.ErrNotFound):
		status = http.StatusNotFound
		code = "not_found"
		msg = "見つかりません"
	case errors.Is(err, store.ErrInvalid), isDecodeError(err):
		status = http.StatusBadRequest
		code = "invalid"
		msg = "要求の形式を確認してください"
	default:
		var ve *validate.Error
		if errors.As(err, &ve) {
			status = http.StatusBadRequest
			code = ve.Code
			msg = ve.Message
		} else {
			log.Printf("request error: %v", err)
		}
	}
	if isForm(r) {
		http.Redirect(w, r, formLocation(formPath, code), http.StatusSeeOther)
		return
	}
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

func formLocation(formPath, code string) string {
	sep := "?"
	if strings.Contains(formPath, "?") {
		sep = "&"
	}
	return formPath + sep + "error=" + url.QueryEscape(code)
}

func isForm(r *http.Request) bool {
	ct := r.Header.Get("Content-Type")
	return strings.Contains(ct, "application/x-www-form-urlencoded") || strings.Contains(ct, "multipart/form-data")
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func isDecodeError(err error) bool {
	if err == nil {
		return false
	}
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	var max *http.MaxBytesError
	if errors.As(err, &syntax) || errors.As(err, &kind) || errors.As(err, &max) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "unknown field") || strings.Contains(msg, "unexpected EOF") || strings.Contains(msg, "EOF")
}

func bearerOK(header, want string) bool {
	const prefix = "Bearer "
	if want == "" || len(header) <= len(prefix) || header[:len(prefix)] != prefix {
		return false
	}
	sumGot := sha256.Sum256([]byte(header[len(prefix):]))
	sumWant := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(sumGot[:], sumWant[:]) == 1
}

func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int((7 * 24 * time.Hour).Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start).Truncate(time.Millisecond))
	})
}

func recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("panic: %v", v)
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

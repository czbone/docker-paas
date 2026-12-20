package store

import (
	"encoding/json"
	"errors"
	"time"

	"docker-paas/internal/jobspec"
	"docker-paas/internal/runtime"
	"docker-paas/internal/validate"
)

var (
	ErrNotFound             = errors.New("not found")
	ErrCredentials          = errors.New("credentials")
	ErrAgentOffline         = errors.New("agent offline")
	ErrModeMismatch         = errors.New("mode mismatch")
	ErrPortInUse            = errors.New("port in use")
	ErrJobActive            = errors.New("job active")
	ErrNoJob                = errors.New("no job")
	ErrInvalid              = errors.New("invalid")
	ErrNameInUse            = errors.New("name in use")
	ErrApplicationNameInUse = errors.New("application name in use")
	ErrEnvironmentProtected = errors.New("environment protected")
	ErrEnvironmentInUse     = errors.New("environment in use")
	ErrNothingToRollback    = errors.New("nothing to rollback")
	ErrNotStopped           = errors.New("not stopped")
	ErrHostnameInUse        = errors.New("hostname in use")
	ErrBackupNotReady       = errors.New("backup not ready")
)

// User is an administrator.
type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// Environment is one Docker engine registered with the control plane.
type Environment struct {
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	RuntimeMode   string             `json:"runtime_mode"`
	Status        string             `json:"status"`
	EngineVersion string             `json:"engine_version"`
	SwarmID       string             `json:"swarm_id"`
	SwarmState    string             `json:"swarm_state"`
	DetectedMode  string             `json:"detected_mode"`
	LastSeenAt    *time.Time         `json:"last_seen_at"`
	Fresh         bool               `json:"fresh"`
	Capabilities  runtime.Capability `json:"capabilities"`
}

// Application is the desired definition plus the last observation.
type Application struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	RepoURL          string            `json:"repo_url"`
	Branch           string            `json:"branch"`
	DockerfilePath   string            `json:"dockerfile_path"`
	HostPort         int               `json:"host_port"`
	ContainerPort    int               `json:"container_port"`
	EnvironmentID    string            `json:"environment_id"`
	DesiredState     string            `json:"desired_state"`
	ObservedStatus   string            `json:"observed_status"`
	HealthStatus     string            `json:"health_status"`
	ContainerID      string            `json:"container_id"`
	ImageRef         string            `json:"image_ref"`
	LogTail          string            `json:"log_tail,omitempty"`
	ObservedAt       *time.Time        `json:"observed_at"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
	Hostnames        []string          `json:"hostnames"`
	Runtime          string            `json:"runtime"`
	ComposePath      string            `json:"compose_path"`
	PublishedService string            `json:"published_service"`
	CPULimit         string            `json:"cpu_limit"`
	MemoryLimitMiB   *int              `json:"memory_limit_mib"`
	Volumes          []Volume          `json:"volumes,omitempty"`
	Env              []validate.EnvVar `json:"env,omitempty"`
	SecretNames      []string          `json:"secret_names,omitempty"`
}

// Volume is one named volume row.
type Volume struct {
	ID            string  `json:"id"`
	ApplicationID *string `json:"application_id"`
	EnvironmentID string  `json:"environment_id"`
	Name          string  `json:"name"`
	Path          string  `json:"path"`
	Service       string  `json:"service"`
	DockerName    string  `json:"docker_name"`
}

// ConfigView is the confirmed limits, volumes, env, and secret names.
type ConfigView struct {
	CPULimit       string            `json:"cpu_limit"`
	MemoryLimitMiB *int              `json:"memory_limit_mib"`
	Volumes        []Volume          `json:"volumes"`
	Env            []validate.EnvVar `json:"env"`
	SecretNames    []string          `json:"secret_names"`
}

// ConfigChange is the result of a config update. Job is set when configure was queued.
type ConfigChange struct {
	Config ConfigView
	Job    *Job
}

// RuntimeConfig is the decrypted settings an agent needs to start containers.
type RuntimeConfig struct {
	CPULimit       string                 `json:"cpu_limit"`
	MemoryLimitMiB *int                   `json:"memory_limit_mib"`
	Volumes        []validate.VolumeMount `json:"volumes"`
	Env            []validate.EnvVar      `json:"env"`
	Secrets        []validate.EnvVar      `json:"secrets"`
}

// AuditLog is one recorded administrator change.
type AuditLog struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	Action     string    `json:"action"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	TargetName string    `json:"target_name"`
	Result     string    `json:"result"`
}

// ComposeServiceStatus is a supplemental compose service observation.
type ComposeServiceStatus struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Deployment is one requested rollout.
type Deployment struct {
	ID             string     `json:"id"`
	ApplicationID  string     `json:"application_id"`
	RepoURL        string     `json:"repo_url"`
	Branch         string     `json:"branch"`
	DockerfilePath string     `json:"dockerfile_path"`
	HostPort       int        `json:"host_port"`
	ContainerPort  int        `json:"container_port"`
	Action         string     `json:"action"`
	Status         string     `json:"status"`
	ImageRef       string     `json:"image_ref"`
	ContainerID    string     `json:"container_id"`
	Error          string     `json:"error,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	FinishedAt     *time.Time `json:"finished_at"`
}

// Job is work the agent claims.
type Job struct {
	ID            string          `json:"id"`
	ApplicationID string          `json:"application_id"`
	DeploymentID  string          `json:"deployment_id,omitempty"`
	Type          string          `json:"type"`
	Status        string          `json:"status"`
	Payload       json.RawMessage `json:"payload"`
	Error         string          `json:"error,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	StartedAt     *time.Time      `json:"started_at"`
	FinishedAt    *time.Time      `json:"finished_at"`
}

// ApplicationDetail is the management view of one application.
type ApplicationDetail struct {
	Application      Application            `json:"application"`
	Deployments      []Deployment           `json:"deployments"`
	Jobs             []Job                  `json:"jobs"`
	RollbackImageRef string                 `json:"rollback_image_ref"`
	Hostnames        []string               `json:"hostnames"`
	Volumes          []Volume               `json:"volumes"`
	Env              []validate.EnvVar      `json:"env"`
	SecretNames      []string               `json:"secret_names"`
	Services         []ComposeServiceStatus `json:"services,omitempty"`
}

// HostnameChange is the result of adding or removing an application hostname.
// Job is set when a publish job was queued.
type HostnameChange struct {
	Hostnames []string
	Job       *Job
}

// LogView is the stored log tail.
type LogView struct {
	ApplicationID  string     `json:"application_id"`
	Logs           string     `json:"logs"`
	ObservedStatus string     `json:"observed_status"`
	ObservedAt     *time.Time `json:"observed_at"`
}

// ContainerObservation is one container the agent saw.
type ContainerObservation struct {
	Name          string `json:"name"`
	ID            string `json:"id"`
	Status        string `json:"status"`
	Health        string `json:"health"`
	Logs          string `json:"logs"`
	ApplicationID string `json:"application_id"`
	Service       string `json:"service,omitempty"`
}

// AgentAuth is the agent selected by a bearer token.
type AgentAuth struct {
	ID            string
	EnvironmentID string
	Name          string
}

// EngineReport is Docker information from the agent.
// A nil Containers pointer leaves observations unchanged.
type EngineReport struct {
	EngineVersion string
	SwarmState    string
	SwarmID       string
	Containers    *[]ContainerObservation
}

// JobResult is the agent's report for one job.
type JobResult struct {
	Status           string                            `json:"status"`
	Error            string                            `json:"error"`
	ContainerID      string                            `json:"container_id"`
	ImageRef         string                            `json:"image_ref"`
	Logs             string                            `json:"logs"`
	ObservedStatus   string                            `json:"observed_status"`
	ImageRefs        map[string]string                 `json:"image_refs,omitempty"`
	ComposeRuntime   map[string]jobspec.ComposeService `json:"compose_runtime,omitempty"`
	ResticSnapshotID string                            `json:"restic_snapshot_id,omitempty"`
	Warnings         []string                          `json:"warnings,omitempty"`
	RestorePhase     string                            `json:"restore_phase,omitempty"`
	Units            []string                          `json:"units,omitempty"`
	SnapshotPayload  json.RawMessage                   `json:"snapshot_payload,omitempty"`
}

// BackupDestination is the confirmed S3 destination without secrets.
type BackupDestination struct {
	Endpoint   string     `json:"endpoint"`
	Bucket     string     `json:"bucket"`
	Prefix     string     `json:"prefix"`
	Region     string     `json:"region"`
	Configured bool       `json:"configured"`
	VerifiedAt *time.Time `json:"verified_at"`
}

// BackupSettings is one application's backup settings.
type BackupSettings struct {
	Directories      []string `json:"directories"`
	DirectoryMode    string   `json:"directory_mode"`
	DatabaseEnabled  bool     `json:"database_enabled"`
	DatabaseService  string   `json:"database_service"`
	DatabaseKind     string   `json:"database_kind"`
	DatabaseMode     string   `json:"database_mode"`
	DatabaseDataPath string   `json:"database_data_path"`
	CustomExecutable string   `json:"custom_executable"`
	CustomArgs       []string `json:"custom_args"`
	CustomOutput     string   `json:"custom_output"`
	CustomTimeoutSec *int     `json:"custom_timeout_sec"`
	StopScope        string   `json:"stop_scope"`
}

// BackupSnapshot is one recorded backup result.
type BackupSnapshot struct {
	ID               string          `json:"id"`
	JobID            string          `json:"job_id,omitempty"`
	Kind             string          `json:"kind"`
	ApplicationID    string          `json:"application_id,omitempty"`
	ApplicationName  string          `json:"application_name"`
	EnvironmentID    string          `json:"environment_id,omitempty"`
	Mode             string          `json:"mode"`
	Destination      string          `json:"destination"`
	ResticSnapshotID string          `json:"restic_snapshot_id"`
	Status           string          `json:"status"`
	Warnings         []string        `json:"warnings"`
	Units            []string        `json:"units"`
	Payload          json.RawMessage `json:"payload,omitempty"`
	Error            string          `json:"error,omitempty"`
	StartedAt        time.Time       `json:"started_at"`
	FinishedAt       *time.Time      `json:"finished_at"`
}

// RestorePreview is the confirmation view before restore.
type RestorePreview struct {
	EnvironmentID   string   `json:"environment_id"`
	EnvironmentName string   `json:"environment_name"`
	ApplicationID   string   `json:"application_id"`
	ApplicationName string   `json:"application_name"`
	SnapshotID      string   `json:"snapshot_id"`
	Units           []string `json:"units"`
	Overwrite       []string `json:"overwrite"`
	Volumes         []string `json:"volumes"`
	Database        string   `json:"database"`
	RestartPolicy   string   `json:"restart_policy"`
}

// BackupConfig is the secret material a running backup or restore job may use.
type BackupConfig struct {
	Endpoint         string            `json:"endpoint"`
	Bucket           string            `json:"bucket"`
	Prefix           string            `json:"prefix"`
	Region           string            `json:"region"`
	AccessKey        string            `json:"access_key"`
	SecretKey        string            `json:"secret_key"`
	ResticPassword   string            `json:"restic_password"`
	Kind             string            `json:"kind"`
	Mode             string            `json:"mode"`
	ApplicationID    string            `json:"application_id,omitempty"`
	Runtime          string            `json:"runtime,omitempty"`
	PublishedService string            `json:"published_service,omitempty"`
	ContainerName    string            `json:"container_name,omitempty"`
	Settings         BackupSettings    `json:"settings"`
	Volumes          []Volume          `json:"volumes"`
	Snapshot         *BackupSnapshot   `json:"snapshot,omitempty"`
	Units            []string          `json:"units,omitempty"`
	ObservedStatus   string            `json:"observed_status,omitempty"`
	DesiredState     string            `json:"desired_state,omitempty"`
	CPULimit         string            `json:"cpu_limit,omitempty"`
	MemoryLimitMiB   *int              `json:"memory_limit_mib,omitempty"`
	Env              []validate.EnvVar `json:"env,omitempty"`
	SecretCipher     []SecretCipher    `json:"secret_cipher,omitempty"`
}

// SecretCipher is a stored secret ciphertext for backup. The value is not plaintext.
type SecretCipher struct {
	Name       string `json:"name"`
	Ciphertext string `json:"ciphertext"`
}

// ProtectionStatus is CrowdSec and host firewall visibility.
type ProtectionStatus struct {
	HTTPHTTPS string `json:"http_https"`
	SSH       string `json:"ssh"`
	Firewall  string `json:"firewall"`
	Detail    string `json:"detail"`
}

// AppInput is the validated application definition stored by this package.
type AppInput = validate.AppInput

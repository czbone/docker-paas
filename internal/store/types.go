package store

import (
	"encoding/json"
	"errors"
	"time"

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
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	RepoURL        string     `json:"repo_url"`
	Branch         string     `json:"branch"`
	DockerfilePath string     `json:"dockerfile_path"`
	HostPort       int        `json:"host_port"`
	ContainerPort  int        `json:"container_port"`
	EnvironmentID  string     `json:"environment_id"`
	DesiredState   string     `json:"desired_state"`
	ObservedStatus string     `json:"observed_status"`
	HealthStatus   string     `json:"health_status"`
	ContainerID    string     `json:"container_id"`
	ImageRef       string     `json:"image_ref"`
	LogTail        string     `json:"log_tail,omitempty"`
	ObservedAt     *time.Time `json:"observed_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	Hostnames      []string   `json:"hostnames"`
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
	Application      Application  `json:"application"`
	Deployments      []Deployment `json:"deployments"`
	Jobs             []Job        `json:"jobs"`
	RollbackImageRef string       `json:"rollback_image_ref"`
	Hostnames        []string     `json:"hostnames"`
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
	Status         string `json:"status"`
	Error          string `json:"error"`
	ContainerID    string `json:"container_id"`
	ImageRef       string `json:"image_ref"`
	Logs           string `json:"logs"`
	ObservedStatus string `json:"observed_status"`
}

// AppInput is the validated application definition stored by this package.
type AppInput = validate.AppInput

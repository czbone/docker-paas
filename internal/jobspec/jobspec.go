package jobspec

// Deploy is the payload of a deploy job.
type Deploy struct {
	ApplicationID    string   `json:"application_id"`
	DeploymentID     string   `json:"deployment_id"`
	RepoURL          string   `json:"repo_url"`
	Branch           string   `json:"branch"`
	DockerfilePath   string   `json:"dockerfile_path"`
	HostPort         int      `json:"host_port"`
	ContainerPort    int      `json:"container_port"`
	ContainerName    string   `json:"container_name"`
	Network          string   `json:"network,omitempty"`
	Hostnames        []string `json:"hostnames,omitempty"`
	CertResolver     string   `json:"cert_resolver,omitempty"`
	Runtime          string   `json:"runtime,omitempty"`
	ComposePath      string   `json:"compose_path,omitempty"`
	PublishedService string   `json:"published_service,omitempty"`
}

// Delete is the payload of an application delete job.
// ImageRefs are local tags for that application. A missing tag is success.
type Delete struct {
	ApplicationID string   `json:"application_id"`
	ImageRefs     []string `json:"image_refs"`
}

// Stop is the payload of a stop job.
type Stop struct {
	ApplicationID string `json:"application_id"`
	ContainerName string `json:"container_name"`
}

// Rollback is the payload of a rollback job. ImageRef is a local tag already on the engine.
type Rollback struct {
	ApplicationID    string                    `json:"application_id"`
	DeploymentID     string                    `json:"deployment_id"`
	ImageRef         string                    `json:"image_ref"`
	HostPort         int                       `json:"host_port"`
	ContainerPort    int                       `json:"container_port"`
	ContainerName    string                    `json:"container_name"`
	Network          string                    `json:"network,omitempty"`
	Hostnames        []string                  `json:"hostnames,omitempty"`
	CertResolver     string                    `json:"cert_resolver,omitempty"`
	Runtime          string                    `json:"runtime,omitempty"`
	PublishedService string                    `json:"published_service,omitempty"`
	ImageRefs        map[string]string         `json:"image_refs,omitempty"`
	ComposeRuntime   map[string]ComposeService `json:"compose_runtime,omitempty"`
}

// Publish is the payload of a hostname publish job. ImageRef is the current local tag.
type Publish struct {
	ApplicationID    string                    `json:"application_id"`
	ImageRef         string                    `json:"image_ref"`
	Hostnames        []string                  `json:"hostnames"`
	HostPort         int                       `json:"host_port"`
	ContainerPort    int                       `json:"container_port"`
	ContainerName    string                    `json:"container_name"`
	Network          string                    `json:"network,omitempty"`
	CertResolver     string                    `json:"cert_resolver,omitempty"`
	Runtime          string                    `json:"runtime,omitempty"`
	PublishedService string                    `json:"published_service,omitempty"`
	ImageRefs        map[string]string         `json:"image_refs,omitempty"`
	ComposeRuntime   map[string]ComposeService `json:"compose_runtime,omitempty"`
}

// ComposeService is the recreate-time environment and dependencies of one Compose service.
type ComposeService struct {
	Env       []string `json:"env,omitempty"`
	DependsOn []string `json:"depends_on,omitempty"`
}

// Configure is the payload of a running config change. Secret values are not included.
type Configure struct {
	ApplicationID    string                    `json:"application_id"`
	ImageRef         string                    `json:"image_ref"`
	HostPort         int                       `json:"host_port"`
	ContainerPort    int                       `json:"container_port"`
	ContainerName    string                    `json:"container_name"`
	Network          string                    `json:"network,omitempty"`
	Hostnames        []string                  `json:"hostnames,omitempty"`
	CertResolver     string                    `json:"cert_resolver,omitempty"`
	Runtime          string                    `json:"runtime,omitempty"`
	PublishedService string                    `json:"published_service,omitempty"`
	ImageRefs        map[string]string         `json:"image_refs,omitempty"`
	ComposeRuntime   map[string]ComposeService `json:"compose_runtime,omitempty"`
	CPULimit         string                    `json:"cpu_limit,omitempty"`
	MemoryLimitMiB   *int                      `json:"memory_limit_mib,omitempty"`
	Volumes          []string                  `json:"volumes,omitempty"`
	EnvNames         []string                  `json:"env_names,omitempty"`
	SecretNames      []string                  `json:"secret_names,omitempty"`
}

// VolumeDelete is the payload of an explicit volume removal.
type VolumeDelete struct {
	VolumeID      string `json:"volume_id"`
	DockerName    string `json:"docker_name"`
	ApplicationID string `json:"application_id"`
	EnvironmentID string `json:"environment_id"`
}

// Backup is the payload of a system or application backup. Secrets are not included.
type Backup struct {
	Kind          string `json:"kind"`
	ApplicationID string `json:"application_id,omitempty"`
	SnapshotID    string `json:"snapshot_id"`
	Mode          string `json:"mode"`
	PreRestore    bool   `json:"pre_restore,omitempty"`
	RestoreJobID  string `json:"restore_job_id,omitempty"`
}

// Restore is the payload of a manual restore. Secrets are not included.
type Restore struct {
	ApplicationID string   `json:"application_id"`
	SnapshotID    string   `json:"snapshot_id"`
	RestoreID     string   `json:"restore_id"`
	Units         []string `json:"units"`
}

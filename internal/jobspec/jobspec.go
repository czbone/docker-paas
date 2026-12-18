package jobspec

// Deploy is the payload of a deploy job.
type Deploy struct {
	ApplicationID  string   `json:"application_id"`
	DeploymentID   string   `json:"deployment_id"`
	RepoURL        string   `json:"repo_url"`
	Branch         string   `json:"branch"`
	DockerfilePath string   `json:"dockerfile_path"`
	HostPort       int      `json:"host_port"`
	ContainerPort  int      `json:"container_port"`
	ContainerName  string   `json:"container_name"`
	Network        string   `json:"network,omitempty"`
	Hostnames      []string `json:"hostnames,omitempty"`
	CertResolver   string   `json:"cert_resolver,omitempty"`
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
	ApplicationID string   `json:"application_id"`
	DeploymentID  string   `json:"deployment_id"`
	ImageRef      string   `json:"image_ref"`
	HostPort      int      `json:"host_port"`
	ContainerPort int      `json:"container_port"`
	ContainerName string   `json:"container_name"`
	Network       string   `json:"network,omitempty"`
	Hostnames     []string `json:"hostnames,omitempty"`
	CertResolver  string   `json:"cert_resolver,omitempty"`
}

// Publish is the payload of a hostname publish job. ImageRef is the current local tag.
type Publish struct {
	ApplicationID string   `json:"application_id"`
	ImageRef      string   `json:"image_ref"`
	Hostnames     []string `json:"hostnames"`
	HostPort      int      `json:"host_port"`
	ContainerPort int      `json:"container_port"`
	ContainerName string   `json:"container_name"`
	Network       string   `json:"network,omitempty"`
	CertResolver  string   `json:"cert_resolver,omitempty"`
}

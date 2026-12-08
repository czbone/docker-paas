package jobspec

// Deploy is the payload of a deploy job.
type Deploy struct {
	ApplicationID  string `json:"application_id"`
	DeploymentID   string `json:"deployment_id"`
	RepoURL        string `json:"repo_url"`
	Branch         string `json:"branch"`
	DockerfilePath string `json:"dockerfile_path"`
	HostPort       int    `json:"host_port"`
	ContainerPort  int    `json:"container_port"`
	ContainerName  string `json:"container_name"`
}

// Stop is the payload of a stop job.
type Stop struct {
	ApplicationID string `json:"application_id"`
	ContainerName string `json:"container_name"`
}

package runtime

import "context"

// EngineInfo is the Docker state used to detect the runtime mode.
type EngineInfo struct {
	Version    string
	SwarmState string
	SwarmID    string
}

// Observation is one managed container.
type Observation struct {
	Name          string
	ID            string
	Status        string
	Health        string
	Logs          string
	ApplicationID string
	Service       string
}

// ContainerSpec is a container the standalone adapter creates and starts.
type ContainerSpec struct {
	Name          string
	Image         string
	HostPort      int
	ContainerPort int
	Labels        map[string]string
	Network       string
	Networks      []string
	Aliases       []string
	Env           []string
	Binds         []string
	NanoCPUs      int64
	Memory        int64
	Publish       bool
}

// Reader is the common read surface. Hello and Heartbeat use it for any detected mode.
type Reader interface {
	Info(ctx context.Context) (EngineInfo, error)
	ListManaged(ctx context.Context) ([]Observation, error)
	ContainerLogs(ctx context.Context, id string) (string, error)
}

// Standalone changes containers. There is no Swarm implementation.
// Inspect, start, and remove run only after the detected mode is standalone.
type Standalone interface {
	InspectContainer(ctx context.Context, name, applicationID string) (owned, found bool, err error)
	RunContainer(ctx context.Context, spec ContainerSpec) (string, error)
	RemoveContainer(ctx context.Context, name, applicationID string) error
}

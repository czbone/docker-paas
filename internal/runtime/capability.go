package runtime

import "strings"

// Capability is the derived permission to deploy and stop. It is not stored.
type Capability struct {
	Deploy bool `json:"deploy"`
	Stop   bool `json:"stop"`
}

// CapabilityFor reports deploy and stop from the saved environment.
// Both are true only when it is fresh, connected, and both modes are standalone.
func CapabilityFor(fresh bool, status, registeredMode, detectedMode string) Capability {
	ok := fresh && status == "connected" && registeredMode == "standalone" && detectedMode == "standalone"
	return Capability{Deploy: ok, Stop: ok}
}

// Detect classifies the Swarm state reported by Docker.
// An empty or inactive Swarm is standalone. Active, pending, locked, and error are swarm.
func Detect(swarmState string) string {
	detected, _ := Interpret("standalone", strings.ToLower(strings.TrimSpace(swarmState)))
	return detected
}

package runtime

// AgentFreshSeconds is how recently an agent must have connected before a deploy is accepted.
const AgentFreshSeconds = 30

// Interpret compares the registered runtime mode with the Swarm state reported by Docker.
// An empty or inactive Swarm is standalone. Active, pending, locked, and error are swarm.
func Interpret(registeredMode, swarmState string) (detectedMode, status string) {
	switch swarmState {
	case "", "inactive":
		detectedMode = "standalone"
	case "active", "pending", "locked", "error":
		detectedMode = "swarm"
	default:
		detectedMode = "unknown"
	}
	if registeredMode != "standalone" && registeredMode != "swarm" {
		registeredMode = "standalone"
	}
	if detectedMode == "unknown" {
		return detectedMode, "unknown"
	}
	if detectedMode != registeredMode {
		return detectedMode, "mode_mismatch"
	}
	return detectedMode, "connected"
}

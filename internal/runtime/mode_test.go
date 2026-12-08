package runtime

import "testing"

func TestInterpret(t *testing.T) {
	tests := []struct {
		registered string
		swarm      string
		detected   string
		status     string
	}{
		{"standalone", "", "standalone", "connected"},
		{"standalone", "inactive", "standalone", "connected"},
		{"standalone", "active", "swarm", "mode_mismatch"},
		{"standalone", "pending", "swarm", "mode_mismatch"},
		{"standalone", "locked", "swarm", "mode_mismatch"},
		{"standalone", "error", "swarm", "mode_mismatch"},
		{"swarm", "active", "swarm", "connected"},
		{"swarm", "inactive", "standalone", "mode_mismatch"},
		{"standalone", "something-else", "unknown", "unknown"},
	}
	for _, tt := range tests {
		detected, status := Interpret(tt.registered, tt.swarm)
		if detected != tt.detected || status != tt.status {
			t.Fatalf("Interpret(%q, %q) = %q, %q; want %q, %q", tt.registered, tt.swarm, detected, status, tt.detected, tt.status)
		}
	}
}

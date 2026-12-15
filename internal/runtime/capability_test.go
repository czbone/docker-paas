package runtime

import "testing"

func TestCapabilityFor(t *testing.T) {
	tests := []struct {
		name       string
		fresh      bool
		status     string
		registered string
		detected   string
		allow      bool
	}{
		{"connected standalone", true, "connected", "standalone", "standalone", true},
		{"offline", false, "connected", "standalone", "standalone", false},
		{"mismatch", true, "mode_mismatch", "standalone", "swarm", false},
		{"unknown", true, "unknown", "standalone", "unknown", false},
		{"registered swarm", true, "connected", "swarm", "swarm", false},
		{"detected swarm while status connected", true, "connected", "standalone", "swarm", false},
		{"detected empty", true, "connected", "standalone", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CapabilityFor(tt.fresh, tt.status, tt.registered, tt.detected)
			if got.Deploy != tt.allow || got.Stop != tt.allow {
				t.Fatalf("deploy %v stop %v, want %v", got.Deploy, got.Stop, tt.allow)
			}
		})
	}
}

func TestDetect(t *testing.T) {
	tests := []struct {
		swarm string
		want  string
	}{
		{"", "standalone"},
		{"inactive", "standalone"},
		{"  INACTIVE ", "standalone"},
		{"active", "swarm"},
		{"Active", "swarm"},
		{"pending", "swarm"},
		{"locked", "swarm"},
		{"error", "swarm"},
		{"something-else", "unknown"},
	}
	for _, tt := range tests {
		if got := Detect(tt.swarm); got != tt.want {
			t.Fatalf("Detect(%q) = %q, want %q", tt.swarm, got, tt.want)
		}
	}
}

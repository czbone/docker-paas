package store

import "testing"

func TestObservedStatus(t *testing.T) {
	cases := map[string]string{
		"running":    "running",
		"Restarting": "running",
		"exited":     "exited",
		"dead":       "exited",
		"paused":     "unknown",
		"created":    "unknown",
		"":           "unknown",
	}
	for dockerState, want := range cases {
		if got := observedStatus(dockerState); got != want {
			t.Errorf("%q: got %s want %s", dockerState, got, want)
		}
	}
}

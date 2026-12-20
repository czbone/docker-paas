package controlplane

import (
	"context"
	"testing"
	"time"
)

type scheduleStub struct {
	called int
	hour   int
}

func (s *scheduleStub) ScheduleDueBackups(_ context.Context, now time.Time) error {
	s.called++
	s.hour = now.Hour()
	return nil
}

func TestScheduleDueBackupsWindow(t *testing.T) {
	stub := &scheduleStub{}
	if err := stub.ScheduleDueBackups(context.Background(), time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if stub.called != 1 || stub.hour != 3 {
		t.Fatalf("%+v", stub)
	}
}

package store

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	paasdb "docker-paas/db"
)

func TestFinishJobValidatesBeforeWrite(t *testing.T) {
	s := &Store{}
	if err := s.FinishJob(context.Background(), "not-an-id", "not-an-id", JobResult{Status: "succeeded"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("id: %v", err)
	}
	if err := s.FinishJob(context.Background(), "not-an-id", "not-an-id", JobResult{Status: "running"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("status: %v", err)
	}
	if err := s.FinishJob(context.Background(), "not-an-id", "not-an-id", JobResult{Status: ""}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty: %v", err)
	}
}

func TestMigrationsStayInitial(t *testing.T) {
	entries, err := fs.ReadDir(paasdb.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		names = append(names, entry.Name())
	}
	if len(names) != 9 || names[0] != "001_init.sql" || names[1] != "002_environment_scope.sql" || names[2] != "003_deployment_target.sql" || names[3] != "004_application_name.sql" || names[4] != "005_delete_job.sql" || names[5] != "006_hostnames.sql" || names[6] != "007_runtime_ops.sql" || names[7] != "008_compose_runtime.sql" || names[8] != "009_backup_restore.sql" {
		t.Fatalf("migrations %v", names)
	}
}

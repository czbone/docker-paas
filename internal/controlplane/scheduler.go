package controlplane

import (
	"context"
	"log"
	"time"
)

// BackupScheduler queues daily backups.
type BackupScheduler interface {
	ScheduleDueBackups(ctx context.Context, now time.Time) error
}

// RunBackupScheduler checks once a minute for the 03:00 UTC window.
func RunBackupScheduler(ctx context.Context, store BackupScheduler) {
	if err := store.ScheduleDueBackups(ctx, time.Now().UTC()); err != nil {
		log.Printf("backup schedule: %v", err)
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := store.ScheduleDueBackups(ctx, now.UTC()); err != nil {
				log.Printf("backup schedule: %v", err)
			}
		}
	}
}

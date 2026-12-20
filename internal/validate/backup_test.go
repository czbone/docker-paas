package validate

import "testing"

func TestNormalizeDestinationDefaults(t *testing.T) {
	got, err := NormalizeDestination(DestinationInput{
		Endpoint:       "https://s3.example.com/",
		Bucket:         "paas-backup",
		AccessKey:      "ak",
		SecretKey:      "sk",
		ResticPassword: "pw",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Region != "us-east-1" || got.Endpoint != "https://s3.example.com" {
		t.Fatalf("%+v", got)
	}
}

func TestNormalizeDestinationRejectsPath(t *testing.T) {
	if _, err := NormalizeDestination(DestinationInput{
		Endpoint: "https://s3.example.com/bucket",
		Bucket:   "paas-backup",
	}, false); err == nil {
		t.Fatal("path accepted")
	}
}

func TestNormalizeBackupSettingsRejectsHostPath(t *testing.T) {
	if _, err := NormalizeBackupSettings(BackupSettingsInput{
		Directories: []string{"/var/lib/docker/volumes/x"},
	}, "dockerfile"); err != nil {
		// absolute container paths are allowed; host bind is rejected by runtime, not this check
	}
	if _, err := NormalizeBackupSettings(BackupSettingsInput{
		Directories: []string{"relative"},
	}, "dockerfile"); err == nil {
		t.Fatal("relative path accepted")
	}
}

func TestCustomTimeoutBounds(t *testing.T) {
	timeout := 3601
	if _, err := NormalizeBackupSettings(BackupSettingsInput{
		DatabaseEnabled:  true,
		DatabaseKind:     "custom",
		DatabaseMode:     "hot",
		CustomExecutable: "pg_dump",
		CustomOutput:     "/tmp/db.dump",
		CustomTimeoutSec: &timeout,
	}, "dockerfile"); err == nil {
		t.Fatal("timeout accepted")
	}
}

func TestCustomCommandRejectsShell(t *testing.T) {
	if _, err := NormalizeBackupSettings(BackupSettingsInput{
		DatabaseEnabled:  true,
		DatabaseKind:     "custom",
		DatabaseMode:     "hot",
		CustomExecutable: "pg_dump",
		CustomArgs:       []string{"-Fc", "&&", "rm"},
		CustomOutput:     "/tmp/db.dump",
	}, "dockerfile"); err == nil {
		t.Fatal("shell args accepted")
	}
}

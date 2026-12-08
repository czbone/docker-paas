package agent

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestTarSkipsGit(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Dockerfile"), []byte("FROM scratch\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := tarDirectory(&buf, root); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(&buf)
	sawDockerfile := false
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		if hdr.Name == ".git" || stringsHasPrefix(hdr.Name, ".git/") || hdr.Name == ".git/config" {
			t.Fatalf("archive contains %s", hdr.Name)
		}
		if hdr.Name == "Dockerfile" {
			sawDockerfile = true
		}
	}
	if !sawDockerfile {
		t.Fatal("Dockerfile missing from archive")
	}
}

func stringsHasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

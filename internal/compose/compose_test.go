package compose

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAcceptsBuildAndNamedVolume(t *testing.T) {
	dir := t.TempDir()
	body := "services:\n  web:\n    build: .\n    depends_on:\n      - db\n    volumes:\n      - data:/var/lib/data\n  db:\n    image: postgres:16\nvolumes:\n  data:\n"
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Load(dir, "compose.yaml", "web", []string{"web"})
	if err != nil {
		t.Fatal(err)
	}
	if file.Services["web"].Build == nil || file.Services["db"].Image != "postgres:16" {
		t.Fatalf("%+v", file.Services)
	}
	order, err := StartOrder(file)
	if err != nil || len(order) != 2 || order[0] != "db" {
		t.Fatalf("order %v %v", order, err)
	}
}

func TestLoadRejectsBindAndPorts(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services:\n  web:\n    image: nginx\n    ports:\n      - 80:80\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir, "compose.yaml", "web", nil); err == nil {
		t.Fatal("ports accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services:\n  web:\n    image: nginx\n    volumes:\n      - ./data:/data\nvolumes:\n  data:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir, "compose.yaml", "web", nil); err == nil {
		t.Fatal("bind accepted")
	}
}

package controlplane

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminRouteFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := writeAdminRoutes(dir, "http://ui:8000", "letsencrypt", []string{"admin.example.com"}); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(dir, adminRouteFile))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, part := range []string{"Host(`admin.example.com`)", "certResolver: letsencrypt", "http://ui:8000", "websecure"} {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %s in %s", part, text)
		}
	}
	if err := writeAdminRoutes(dir, "http://ui:8000", "letsencrypt", nil); err != nil {
		t.Fatal(err)
	}
	body, err = os.ReadFile(filepath.Join(dir, adminRouteFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "routers: {}") {
		t.Fatalf("%s", body)
	}
}

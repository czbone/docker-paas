package agent

import (
	"strings"
	"testing"
)

func TestGitCloneArgs(t *testing.T) {
	args, err := gitCloneArgs("https://github.com/acme/app.git", "feature/one", "/tmp/dest")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "&&") || strings.Contains(joined, ";") {
		t.Fatalf("unexpected shell syntax: %s", joined)
	}
	if args[len(args)-3] != "--" || args[len(args)-2] != "https://github.com/acme/app" || args[len(args)-1] != "/tmp/dest" {
		t.Fatalf("args %v", args)
	}
	if !contains(args, "--branch") || !contains(args, "feature/one") {
		t.Fatalf("branch missing: %v", args)
	}
	if _, err := gitCloneArgs("https://github.com/acme/app", "-evil", "/tmp/dest"); err == nil {
		t.Fatal("accepted unsafe branch")
	}
	if _, err := gitCloneArgs("file:///tmp/repo", "", "/tmp/dest"); err == nil {
		t.Fatal("accepted non-github url")
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

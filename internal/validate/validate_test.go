package validate

import "testing"

func TestGitHubRepo(t *testing.T) {
	ok := []string{
		"https://github.com/crccheck/docker-hello-world",
		"https://github.com/crccheck/docker-hello-world.git",
		"https://github.com/crccheck/docker-hello-world/",
		"https://github.com/a/b",
	}
	for _, raw := range ok {
		got, err := CanonicalGitHubRepo(raw)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if got == "https://github.com/crccheck/docker-hello-world.git" || got == "" {
			t.Fatalf("not canonical: %s -> %s", raw, got)
		}
	}
	if got, err := CanonicalGitHubRepo("https://github.com/crccheck/docker-hello-world.git"); err != nil || got != "https://github.com/crccheck/docker-hello-world" {
		t.Fatalf("canonical = %q, %v", got, err)
	}

	bad := []string{
		"",
		"http://github.com/a/b",
		"https://github.com/a/b/c",
		"https://user:pass@github.com/a/b",
		"https://github.com/a/b?x=1",
		"ssh://git@github.com/a/b",
		"https://www.github.com/a/b",
		"https://github.com/a/b#frag",
		"https://gitlab.com/a/b",
		"https://github.com/-a/b",
		"https://github.com/a/b.git/extra",
	}
	for _, raw := range bad {
		if _, err := CanonicalGitHubRepo(raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}

func TestDockerfilePath(t *testing.T) {
	for _, p := range []string{"Dockerfile", "examples/hello/Dockerfile", "dir/name.Dockerfile"} {
		if !ValidDockerfilePath(p) {
			t.Fatalf("rejected %q", p)
		}
	}
	for _, p := range []string{"", "../Dockerfile", "/Dockerfile", `foo\Dockerfile`, "foo/../../x", "..", ".", "foo/../../../etc/passwd"} {
		if ValidDockerfilePath(p) {
			t.Fatalf("accepted %q", p)
		}
	}
}

func TestBranch(t *testing.T) {
	for _, b := range []string{"", "main", "feature/foo", "v1.2.3"} {
		if !ValidBranch(b) {
			t.Fatalf("rejected %q", b)
		}
	}
	for _, b := range []string{"-main", "foo..bar", "foo bar", "foo//bar", "/foo", "foo/"} {
		if ValidBranch(b) {
			t.Fatalf("accepted %q", b)
		}
	}
}

func TestNormalizeApp(t *testing.T) {
	got, err := NormalizeApp(AppInput{
		Name:           "こんにちは app",
		RepoURL:        "https://github.com/czbone/docker-paas.git",
		DockerfilePath: "",
		HostPort:       18080,
		ContainerPort:  8080,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.DockerfilePath != "Dockerfile" || got.RepoURL != "https://github.com/czbone/docker-paas" {
		t.Fatalf("%+v", got)
	}
	if _, err := NormalizeApp(AppInput{Name: "ok", RepoURL: "https://github.com/a/b", HostPort: 8000, ContainerPort: 80}); err == nil {
		t.Fatal("port 8000 accepted")
	}
	if err := RejectLocalHostPort("local", 80); err == nil {
		t.Fatal("local port 80 accepted")
	}
	if err := RejectLocalHostPort("edge", 80); err != nil {
		t.Fatal(err)
	}
	if got := Message("invalid_port"); got != "ポートは 1 から 65535 の整数です。8000 は管理画面が使用しています。配置先が local のときは 80 と 443 も使えません" {
		t.Fatalf("invalid_port message %q", got)
	}
}

func TestNormalizeAppComposeAndLimits(t *testing.T) {
	got, err := NormalizeApp(AppInput{
		Name:             "compose-app",
		RepoURL:          "https://github.com/a/b",
		HostPort:         18080,
		ContainerPort:    8080,
		Runtime:          "compose",
		PublishedService: "web",
		CPULimit:         "0.5",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Runtime != "compose" || got.ComposePath != "compose.yaml" || got.DockerfilePath != "" || got.CPULimit != "0.5" {
		t.Fatalf("%+v", got)
	}
	if _, err := NormalizeApp(AppInput{Name: "bad", RepoURL: "https://github.com/a/b", HostPort: 18080, ContainerPort: 80, CPULimit: "0.001"}); err == nil {
		t.Fatal("cpu accepted")
	}
}

func TestNormalizeCPULimit(t *testing.T) {
	ok := map[string]string{
		"":      "",
		"  ":    "",
		"0.01":  "0.01",
		"0.25":  "0.25",
		"1":     "1",
		" 1.50": "1.5",
	}
	for raw, want := range ok {
		got, err := NormalizeCPULimit(raw)
		if err != nil || got != want {
			t.Fatalf("%q -> %q %v, want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"NaN", "Inf", "+Inf", "-Inf", "1e2", "1E-2", "0,25", "+1", "-1", ".5", "1.", "0.001", "abc", "1.2.3"} {
		if _, err := NormalizeCPULimit(raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}

func TestRequireVolumeServices(t *testing.T) {
	services := map[string]struct{}{"web": {}, "db": {}}
	if err := RequireVolumeServices([]VolumeMount{{Name: "data", Path: "/data", Service: "web"}}, services); err != nil {
		t.Fatal(err)
	}
	if err := RequireVolumeServices([]VolumeMount{{Name: "data", Path: "/data", Service: "missing"}}, services); err == nil {
		t.Fatal("missing service accepted")
	}
	if err := RequireVolumeServices([]VolumeMount{{Name: "data", Path: "/data", Service: "web"}}, map[string]struct{}{}); err == nil {
		t.Fatal("empty compose runtime accepted")
	}
}

func TestHostname(t *testing.T) {
	got, err := NormalizeHostname(" App.Example.COM ")
	if err != nil || got != "app.example.com" {
		t.Fatalf("%q %v", got, err)
	}
	for _, name := range []string{"app.example.com", "a-b.example.co.jp"} {
		if !ValidHostname(name) {
			t.Fatalf("rejected %q", name)
		}
	}
	for _, name := range []string{"", "localhost", "app", "*.example.com", "-app.example.com", "app-.example.com", "app.example.com:443", "https://app.example.com", "app.example.com/path", "127.0.0.1", "app..example.com", "app.example.com."} {
		if ValidHostname(name) {
			t.Fatalf("accepted %q", name)
		}
	}
}

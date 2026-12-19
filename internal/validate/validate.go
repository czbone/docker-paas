package validate

import (
	"fmt"
	"math"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"
)

// Error is a rejected user input with a stable code for the management UI.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func coded(code, message string) error {
	return &Error{Code: code, Message: message}
}

// VolumeMount is one named volume attached to an application.
type VolumeMount struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Service string `json:"service,omitempty"`
}

// EnvVar is one plaintext environment variable.
type EnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SecretInput is one secret. An empty Value on update keeps the stored value.
type SecretInput struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// AppInput is a normalized application definition.
type AppInput struct {
	Name             string
	RepoURL          string
	Branch           string
	DockerfilePath   string
	HostPort         int
	ContainerPort    int
	EnvironmentID    string
	Runtime          string
	ComposePath      string
	PublishedService string
	CPULimit         string
	MemoryLimitMiB   *int
	Volumes          []VolumeMount
	Env              []EnvVar
	Secrets          []SecretInput
}

// ConfigInput is a later change to limits, volumes, env, and secrets.
type ConfigInput struct {
	CPULimit       string
	MemoryLimitMiB *int
	Volumes        []VolumeMount
	Env            []EnvVar
	Secrets        []SecretInput
}

// NormalizeApp canonicalizes and checks an application definition.
func NormalizeApp(in AppInput) (AppInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if !ValidName(in.Name) {
		return AppInput{}, coded("invalid_name", "名前は1〜64文字の文字、数字、空白、ピリオド、アンダースコア、ハイフンで指定してください")
	}
	repo, err := CanonicalGitHubRepo(in.RepoURL)
	if err != nil {
		return AppInput{}, err
	}
	in.RepoURL = repo
	in.Branch = strings.TrimSpace(in.Branch)
	if !ValidBranch(in.Branch) {
		return AppInput{}, coded("invalid_branch", "ブランチ名に使えない文字が含まれています")
	}
	in.Runtime = strings.TrimSpace(in.Runtime)
	if in.Runtime == "" {
		in.Runtime = "dockerfile"
	}
	if in.Runtime != "dockerfile" && in.Runtime != "compose" {
		return AppInput{}, coded("invalid", "方式は dockerfile または compose です")
	}
	in.DockerfilePath = strings.TrimSpace(in.DockerfilePath)
	in.ComposePath = strings.TrimSpace(in.ComposePath)
	in.PublishedService = strings.TrimSpace(in.PublishedService)
	if in.Runtime == "compose" {
		if in.ComposePath == "" {
			in.ComposePath = "compose.yaml"
		}
		if !ValidDockerfilePath(in.ComposePath) {
			return AppInput{}, coded("invalid", "Compose ファイルのパスはリポジトリ内の相対パスだけを指定できます")
		}
		if !ValidServiceName(in.PublishedService) {
			return AppInput{}, coded("invalid", "公開するサービス名を確認してください")
		}
		in.DockerfilePath = ""
	} else {
		if in.DockerfilePath == "" {
			in.DockerfilePath = "Dockerfile"
		}
		if !ValidDockerfilePath(in.DockerfilePath) {
			return AppInput{}, coded("invalid_dockerfile", "Dockerfile のパスはリポジトリ内の相対パスだけを指定できます")
		}
		in.ComposePath = ""
		in.PublishedService = ""
	}
	if !validPort(in.ContainerPort) || !validPort(in.HostPort) || in.HostPort == 8000 {
		return AppInput{}, coded("invalid_port", "ポートは 1 から 65535 の整数です。8000 は管理画面が使用しています")
	}
	cfg, err := NormalizeConfig(ConfigInput{
		CPULimit:       in.CPULimit,
		MemoryLimitMiB: in.MemoryLimitMiB,
		Volumes:        in.Volumes,
		Env:            in.Env,
		Secrets:        in.Secrets,
	}, in.Runtime)
	if err != nil {
		return AppInput{}, err
	}
	in.CPULimit = cfg.CPULimit
	in.MemoryLimitMiB = cfg.MemoryLimitMiB
	in.Volumes = cfg.Volumes
	in.Env = cfg.Env
	in.Secrets = cfg.Secrets
	return in, nil
}

// NormalizeConfig checks limits, volumes, env, and secrets.
func NormalizeConfig(in ConfigInput, runtime string) (ConfigInput, error) {
	cpu, err := NormalizeCPULimit(in.CPULimit)
	if err != nil {
		return ConfigInput{}, err
	}
	mem, err := NormalizeMemoryLimit(in.MemoryLimitMiB)
	if err != nil {
		return ConfigInput{}, err
	}
	volumes, err := NormalizeVolumes(in.Volumes, runtime)
	if err != nil {
		return ConfigInput{}, err
	}
	env, secrets, err := NormalizeEnvSecrets(in.Env, in.Secrets)
	if err != nil {
		return ConfigInput{}, err
	}
	return ConfigInput{CPULimit: cpu, MemoryLimitMiB: mem, Volumes: volumes, Env: env, Secrets: secrets}, nil
}

// NormalizeCPULimit accepts empty or a decimal of at least 0.01.
func NormalizeCPULimit(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !validCPULimitText(raw) {
		return "", coded("invalid", "CPU 上限を確認してください")
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0.01 {
		return "", coded("invalid", "CPU 上限を確認してください")
	}
	return strconv.FormatFloat(n, 'f', -1, 64), nil
}

func validCPULimitText(raw string) bool {
	dot := false
	digits := 0
	frac := 0
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '.' {
			if dot || digits == 0 {
				return false
			}
			dot = true
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
		if dot {
			frac++
		} else {
			digits++
		}
	}
	if digits == 0 {
		return false
	}
	if dot && frac == 0 {
		return false
	}
	return true
}

// NormalizeMemoryLimit accepts nil or an integer of at least 6 MiB.
func NormalizeMemoryLimit(raw *int) (*int, error) {
	if raw == nil {
		return nil, nil
	}
	if *raw < 6 {
		return nil, coded("invalid", "メモリ上限を確認してください")
	}
	v := *raw
	return &v, nil
}

// NormalizeVolumes checks named volume mounts.
func NormalizeVolumes(in []VolumeMount, runtime string) ([]VolumeMount, error) {
	out := make([]VolumeMount, 0, len(in))
	names := map[string]bool{}
	paths := map[string]bool{}
	for _, item := range in {
		item.Name = strings.TrimSpace(item.Name)
		item.Path = strings.TrimSpace(item.Path)
		item.Service = strings.TrimSpace(item.Service)
		if item.Name == "" && item.Path == "" && item.Service == "" {
			continue
		}
		if !ValidVolumeName(item.Name) || !ValidMountPath(item.Path) {
			return nil, coded("invalid", "Volume の名前とパスを確認してください")
		}
		if runtime == "compose" {
			if !ValidServiceName(item.Service) {
				return nil, coded("invalid", "Volume を付けるサービス名を確認してください")
			}
		} else {
			item.Service = ""
		}
		if names[item.Name] || paths[item.Path] {
			return nil, coded("invalid", "Volume の名前とパスはアプリケーション内で一意です")
		}
		names[item.Name] = true
		paths[item.Path] = true
		out = append(out, item)
	}
	return out, nil
}

// RequireVolumeServices rejects compose mounts whose service is not in the validated file.
func RequireVolumeServices(volumes []VolumeMount, services map[string]struct{}) error {
	for _, item := range volumes {
		if item.Service == "" {
			return coded("invalid", "Volume を付けるサービス名を確認してください")
		}
		if _, ok := services[item.Service]; !ok {
			return coded("invalid", "Volume を付けるサービス名を確認してください")
		}
	}
	return nil
}

// NormalizeEnvSecrets checks names and overlapping keys.
func NormalizeEnvSecrets(env []EnvVar, secrets []SecretInput) ([]EnvVar, []SecretInput, error) {
	seen := map[string]bool{}
	outEnv := make([]EnvVar, 0, len(env))
	for _, item := range env {
		item.Name = strings.TrimSpace(item.Name)
		if item.Name == "" && item.Value == "" {
			continue
		}
		if !ValidEnvName(item.Name) || len(item.Value) > 4096 {
			return nil, nil, coded("invalid", "環境変数の名前と値を確認してください")
		}
		if seen[item.Name] {
			return nil, nil, coded("invalid", "環境変数と Secret の名前は重ねられません")
		}
		seen[item.Name] = true
		outEnv = append(outEnv, item)
	}
	outSecrets := make([]SecretInput, 0, len(secrets))
	for _, item := range secrets {
		item.Name = strings.TrimSpace(item.Name)
		if item.Name == "" && item.Value == "" {
			continue
		}
		if !ValidEnvName(item.Name) || len(item.Value) > 4096 {
			return nil, nil, coded("invalid", "Secret の名前と値を確認してください")
		}
		if seen[item.Name] {
			return nil, nil, coded("invalid", "環境変数と Secret の名前は重ねられません")
		}
		seen[item.Name] = true
		outSecrets = append(outSecrets, item)
	}
	return outEnv, outSecrets, nil
}

// ValidVolumeName allows a short volume key.
func ValidVolumeName(s string) bool {
	if len(s) < 1 || len(s) > 32 || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// ValidMountPath allows an absolute container path.
func ValidMountPath(p string) bool {
	if len(p) < 1 || len(p) > 200 || p[0] != '/' || strings.Contains(p, "\\") || strings.Contains(p, "..") {
		return false
	}
	if strings.Contains(p, "//") {
		return false
	}
	return true
}

// ValidEnvName allows a POSIX environment variable name.
func ValidEnvName(s string) bool {
	if len(s) < 1 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		digit := c >= '0' && c <= '9'
		if i == 0 && !letter {
			return false
		}
		if !letter && !digit {
			return false
		}
	}
	return true
}

// ValidServiceName allows a compose service name.
func ValidServiceName(s string) bool {
	if len(s) < 1 || len(s) > 64 {
		return false
	}
	c := s[0]
	if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// ParseMemoryMiB reads an optional memory limit from form text.
func ParseMemoryMiB(raw string) (*int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return nil, coded("invalid", "メモリ上限を確認してください")
	}
	return NormalizeMemoryLimit(&n)
}

// RejectLocalHostPort refuses 80 and 443 on the install target.
func RejectLocalHostPort(environmentName string, hostPort int) error {
	if environmentName == "local" && (hostPort == 80 || hostPort == 443) {
		return coded("invalid_port", "配置先が local のとき、80 と 443 は Traefik が使用しています")
	}
	return nil
}

// NormalizeHostname lowercases and checks an SSL hostname.
func NormalizeHostname(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	if !ValidHostname(name) {
		return "", coded("invalid", "ホスト名の形式を確認してください")
	}
	return name, nil
}

// ValidHostname reports whether name is a DNS hostname this system accepts.
func ValidHostname(name string) bool {
	if len(name) < 1 || len(name) > 253 || !strings.Contains(name, ".") {
		return false
	}
	if strings.ContainsAny(name, "*/:[]") || strings.Contains(name, "..") {
		return false
	}
	if ipLike(name) {
		return false
	}
	labels := strings.Split(name, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if !validHostnameLabel(label) {
			return false
		}
	}
	return true
}

func validHostnameLabel(label string) bool {
	if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for i := 0; i < len(label); i++ {
		c := label[i]
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func ipLike(name string) bool {
	parts := strings.Split(name, ".")
	if len(parts) != 4 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		n := 0
		for i := 0; i < len(part); i++ {
			if part[i] < '0' || part[i] > '9' {
				return false
			}
			n = n*10 + int(part[i]-'0')
			if n > 255 {
				return false
			}
		}
	}
	return true
}

// ValidName allows letters, digits, spaces, and a few separators.
func ValidName(s string) bool {
	runes := []rune(s)
	if len(runes) < 1 || len(runes) > 64 {
		return false
	}
	for _, r := range runes {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_' || r == '.' {
			continue
		}
		return false
	}
	return strings.TrimSpace(s) != ""
}

// CanonicalGitHubRepo accepts only https://github.com/owner/repo.
func CanonicalGitHubRepo(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", coded("invalid_repo", "公開 GitHub リポジトリの https://github.com/owner/repo 形式だけを受け付けます")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", coded("invalid_repo", "公開 GitHub リポジトリの https://github.com/owner/repo 形式だけを受け付けます")
	}
	owner := parts[0]
	repo := strings.TrimSuffix(parts[1], ".git")
	if !gitHubPathPart(owner) || !gitHubPathPart(repo) {
		return "", coded("invalid_repo", "公開 GitHub リポジトリの https://github.com/owner/repo 形式だけを受け付けます")
	}
	return "https://github.com/" + owner + "/" + repo, nil
}

func gitHubPathPart(s string) bool {
	if len(s) < 1 || len(s) > 100 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	if s[0] == '-' || s[0] == '.' || s[len(s)-1] == '-' || s[len(s)-1] == '.' {
		return false
	}
	return true
}

// ValidBranch allows an empty value, which means the remote default branch.
func ValidBranch(s string) bool {
	if s == "" {
		return true
	}
	if len(s) > 128 || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") || strings.Contains(s, "..") || strings.Contains(s, "//") {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '/' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// ValidDockerfilePath allows a relative path inside the repository.
func ValidDockerfilePath(p string) bool {
	if p == "" || len(p) > 200 {
		return false
	}
	if strings.Contains(p, "\\") || strings.ContainsRune(p, 0) || strings.Contains(p, "//") {
		return false
	}
	if path.IsAbs(p) {
		return false
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return false
	}
	return true
}

func validPort(p int) bool {
	return p >= 1 && p <= 65535
}

// AsError unwraps a validation error.
func AsError(err error) (*Error, bool) {
	var target *Error
	if err == nil {
		return nil, false
	}
	if ok := as(err, &target); ok {
		return target, true
	}
	return nil, false
}

func as(err error, target **Error) bool {
	e, ok := err.(*Error)
	if !ok {
		return false
	}
	*target = e
	return true
}

// Message returns the Japanese text for a validation code.
func Message(code string) string {
	switch code {
	case "invalid_name":
		return "名前は1〜64文字の文字、数字、空白、ピリオド、アンダースコア、ハイフンで指定してください"
	case "invalid_repo":
		return "公開 GitHub リポジトリの https://github.com/owner/repo 形式だけを受け付けます"
	case "invalid_branch":
		return "ブランチ名に使えない文字が含まれています"
	case "invalid_dockerfile":
		return "Dockerfile のパスはリポジトリ内の相対パスだけを指定できます"
	case "invalid_port":
		return "ポートは 1 から 65535 の整数です。8000 は管理画面が使用しています。配置先が local のときは 80 と 443 も使えません"
	default:
		return fmt.Sprintf("入力を確認してください (%s)", code)
	}
}

// NormalizeEnvironmentName checks a Docker Environment name.
// The name local is reserved for the install target.
func NormalizeEnvironmentName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "local" || !validEnvironmentName(name) {
		return "", coded("invalid", "名前は1〜64文字の英数字、ピリオド、アンダースコア、ハイフンで指定してください。local は使えません")
	}
	return name, nil
}

func validEnvironmentName(s string) bool {
	if len(s) < 1 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_':
		case c == '.' || c == '-':
			if i == 0 || i == len(s)-1 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

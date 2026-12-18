package validate

import (
	"fmt"
	"net/url"
	"path"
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

// AppInput is a normalized application definition.
type AppInput struct {
	Name           string
	RepoURL        string
	Branch         string
	DockerfilePath string
	HostPort       int
	ContainerPort  int
	EnvironmentID  string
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
	in.DockerfilePath = strings.TrimSpace(in.DockerfilePath)
	if in.DockerfilePath == "" {
		in.DockerfilePath = "Dockerfile"
	}
	if !ValidDockerfilePath(in.DockerfilePath) {
		return AppInput{}, coded("invalid_dockerfile", "Dockerfile のパスはリポジトリ内の相対パスだけを指定できます")
	}
	if !validPort(in.ContainerPort) || !validPort(in.HostPort) || in.HostPort == 8000 {
		return AppInput{}, coded("invalid_port", "ポートは 1 から 65535 の整数です。8000 は管理画面が使用しています")
	}
	return in, nil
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

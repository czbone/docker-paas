package compose

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// File is a validated compose document.
type File struct {
	Services map[string]Service
	Volumes  map[string]struct{}
}

// Service is one accepted compose service.
type Service struct {
	Name       string
	Image      string
	Build      *Build
	DependsOn  []string
	Env        []string
	VolumeRefs []string
}

// Build is a local image build.
type Build struct {
	Context    string
	Dockerfile string
}

var allowedService = map[string]bool{
	"build": true, "image": true, "environment": true, "volumes": true, "depends_on": true,
}

// Load reads and validates a compose file inside root.
func Load(root, rel, published string, volumeServices []string) (File, error) {
	full, err := regularFile(root, rel)
	if err != nil {
		return File{}, err
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return File{}, fmt.Errorf("Compose ファイルを読めません")
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return File{}, fmt.Errorf("Compose ファイルを解釈できません")
	}
	for key := range doc {
		if key != "services" && key != "volumes" {
			return File{}, fmt.Errorf("Compose ファイルに使えない項目があります")
		}
	}
	servicesRaw, _ := doc["services"].(map[string]any)
	if len(servicesRaw) == 0 {
		return File{}, fmt.Errorf("Compose ファイルにサービスがありません")
	}
	named := map[string]struct{}{}
	if volumesRaw, ok := doc["volumes"].(map[string]any); ok {
		for name, value := range volumesRaw {
			if value != nil {
				if m, ok := value.(map[string]any); ok && len(m) > 0 {
					return File{}, fmt.Errorf("Compose の Volume 定義を受け付けません")
				}
			}
			named[name] = struct{}{}
		}
	}
	out := File{Services: map[string]Service{}, Volumes: named}
	base := filepath.Dir(full)
	for name, rawSvc := range servicesRaw {
		svcMap, ok := rawSvc.(map[string]any)
		if !ok {
			return File{}, fmt.Errorf("サービス %s の定義が不正です", name)
		}
		svc, err := parseService(name, svcMap, named)
		if err != nil {
			return File{}, err
		}
		if svc.Build != nil {
			ctx := svc.Build.Context
			if ctx == "" {
				ctx = "."
			}
			resolved := filepath.Join(base, filepath.FromSlash(ctx))
			relBack, err := filepath.Rel(root, resolved)
			if err != nil || relBack == ".." || strings.HasPrefix(relBack, ".."+string(filepath.Separator)) {
				return File{}, fmt.Errorf("ビルドコンテキストがリポジトリの外を指しています")
			}
			svc.Build.Context = resolved
		}
		out.Services[name] = svc
	}
	if _, ok := out.Services[published]; !ok {
		return File{}, fmt.Errorf("公開するサービスが Compose ファイルにありません")
	}
	for _, service := range volumeServices {
		if service == "" {
			continue
		}
		if _, ok := out.Services[service]; !ok {
			return File{}, fmt.Errorf("Volume を付けるサービスが Compose ファイルにありません")
		}
	}
	if _, err := StartOrder(out); err != nil {
		return File{}, err
	}
	return out, nil
}

func parseService(name string, raw map[string]any, named map[string]struct{}) (Service, error) {
	for key := range raw {
		if !allowedService[key] {
			return Service{}, fmt.Errorf("サービス %s に使えない項目があります", name)
		}
	}
	svc := Service{Name: name}
	if image, ok := raw["image"].(string); ok {
		svc.Image = strings.TrimSpace(image)
	}
	if build, ok := raw["build"]; ok {
		parsed, err := parseBuild(build)
		if err != nil {
			return Service{}, err
		}
		svc.Build = parsed
	}
	if svc.Build == nil && svc.Image == "" {
		return Service{}, fmt.Errorf("サービス %s には build または image が必要です", name)
	}
	env, err := parseEnv(raw["environment"])
	if err != nil {
		return Service{}, err
	}
	svc.Env = env
	vols, err := parseVolumes(raw["volumes"], named)
	if err != nil {
		return Service{}, err
	}
	svc.VolumeRefs = vols
	deps, err := parseDepends(raw["depends_on"])
	if err != nil {
		return Service{}, err
	}
	svc.DependsOn = deps
	return svc, nil
}

func parseBuild(raw any) (*Build, error) {
	switch v := raw.(type) {
	case string:
		return &Build{Context: v, Dockerfile: "Dockerfile"}, nil
	case map[string]any:
		for key := range v {
			if key != "context" && key != "dockerfile" {
				return nil, fmt.Errorf("build に使えない項目があります")
			}
		}
		b := &Build{Context: ".", Dockerfile: "Dockerfile"}
		if ctx, ok := v["context"].(string); ok && ctx != "" {
			b.Context = ctx
		}
		if df, ok := v["dockerfile"].(string); ok && df != "" {
			b.Dockerfile = df
		}
		return b, nil
	default:
		return nil, fmt.Errorf("build の形式が不正です")
	}
}

func parseEnv(raw any) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	switch v := raw.(type) {
	case map[string]any:
		out := make([]string, 0, len(v))
		for key, value := range v {
			out = append(out, fmt.Sprintf("%s=%v", key, value))
		}
		return out, nil
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("環境変数の形式が不正です")
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("環境変数の形式が不正です")
	}
}

func parseVolumes(raw any, named map[string]struct{}) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("Volume の形式が不正です")
	}
	out := []string{}
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("bind mount は受け付けません")
		}
		parts := strings.Split(s, ":")
		if len(parts) < 2 {
			return nil, fmt.Errorf("Volume の形式が不正です")
		}
		src := parts[0]
		if strings.Contains(src, "/") || strings.Contains(src, "\\") || strings.HasPrefix(src, ".") {
			return nil, fmt.Errorf("ホストパスと bind mount は受け付けません")
		}
		if _, ok := named[src]; !ok {
			return nil, fmt.Errorf("named Volume 以外は受け付けません")
		}
		out = append(out, s)
	}
	return out, nil
}

func parseDepends(raw any) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	switch v := raw.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("依存関係の形式が不正です")
			}
			out = append(out, s)
		}
		return out, nil
	case map[string]any:
		out := make([]string, 0, len(v))
		for key := range v {
			out = append(out, key)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("依存関係の形式が不正です")
	}
}

// StartOrder returns services in dependency order.
func StartOrder(file File) ([]string, error) {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var order []string
	var visit func(string) error
	visit = func(name string) error {
		switch color[name] {
		case gray:
			return fmt.Errorf("サービスの依存が循環しています")
		case black:
			return nil
		}
		svc, ok := file.Services[name]
		if !ok {
			return fmt.Errorf("依存するサービス %s がありません", name)
		}
		color[name] = gray
		for _, dep := range svc.DependsOn {
			if err := visit(dep); err != nil {
				return err
			}
		}
		color[name] = black
		order = append(order, name)
		return nil
	}
	for name := range file.Services {
		if err := visit(name); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func regularFile(root, rel string) (string, error) {
	clean := path.Clean(rel)
	full := filepath.Join(root, filepath.FromSlash(clean))
	relBack, err := filepath.Rel(root, full)
	if err != nil || relBack == ".." || strings.HasPrefix(relBack, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("Compose ファイルのパスがリポジトリの外を指しています")
	}
	info, err := os.Lstat(full)
	if err != nil {
		return "", fmt.Errorf("Compose ファイルが見つかりません")
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", fmt.Errorf("Compose ファイルは通常ファイルである必要があります")
	}
	return full, nil
}

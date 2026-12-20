package controlplane

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const adminRouteFile = "admin.yaml"

// WriteCrowdSecMiddleware writes the Traefik CrowdSec plugin configuration.
func WriteCrowdSecMiddleware(dir, apiKey string) error {
	return writeCrowdSecMiddleware(dir, apiKey)
}

func writeCrowdSecMiddleware(dir, apiKey string) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	enabled := "false"
	if apiKey != "" {
		enabled = "true"
	}
	body := fmt.Sprintf(`http:
  middlewares:
    crowdsec:
      plugin:
        crowdsec:
          enabled: %s
          crowdsecLapiHost: crowdsec:8080
          crowdsecLapiKey: %q
`, enabled, apiKey)
	return os.WriteFile(filepath.Join(dir, "crowdsec.yaml"), []byte(body), 0o644)
}

func writeAdminRoutes(dir, uiURL, certResolver string, hostnames []string) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	body := adminRouteYAML(uiURL, certResolver, hostnames)
	tmp := filepath.Join(dir, adminRouteFile+".tmp")
	if err := os.WriteFile(tmp, []byte(body), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, adminRouteFile))
}

func readAdminRoutes(dir string) ([]byte, error) {
	if dir == "" {
		return nil, nil
	}
	body, err := os.ReadFile(filepath.Join(dir, adminRouteFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	return body, err
}

func restoreAdminRoutes(dir string, previous []byte) error {
	if dir == "" {
		return nil
	}
	path := filepath.Join(dir, adminRouteFile)
	if previous == nil {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return os.WriteFile(path, previous, 0o644)
}

func adminRouteYAML(uiURL, certResolver string, hostnames []string) string {
	if uiURL == "" {
		uiURL = "http://ui:8000"
	}
	var b strings.Builder
	b.WriteString("http:\n")
	if len(hostnames) == 0 {
		b.WriteString("  routers: {}\n  services: {}\n")
		return b.String()
	}
	b.WriteString("  routers:\n")
	for _, hostname := range hostnames {
		router := adminRouterName(hostname)
		fmt.Fprintf(&b, "    %s:\n", router)
		fmt.Fprintf(&b, "      rule: Host(`%s`)\n", hostname)
		b.WriteString("      entryPoints:\n        - websecure\n")
		fmt.Fprintf(&b, "      service: %s\n", router)
		if certResolver != "" {
			b.WriteString("      tls:\n")
			fmt.Fprintf(&b, "        certResolver: %s\n", certResolver)
		} else {
			b.WriteString("      tls: {}\n")
		}
	}
	b.WriteString("  services:\n")
	for _, hostname := range hostnames {
		router := adminRouterName(hostname)
		fmt.Fprintf(&b, "    %s:\n", router)
		b.WriteString("      loadBalancer:\n        servers:\n")
		fmt.Fprintf(&b, "          - url: %s\n", uiURL)
	}
	return b.String()
}

func adminRouterName(hostname string) string {
	return "admin-" + strings.ReplaceAll(hostname, ".", "-")
}

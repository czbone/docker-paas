package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

	"docker-paas/internal/agent"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	controlURL := os.Getenv("CONTROL_PLANE_URL")
	token := os.Getenv("AGENT_TOKEN")
	socket := os.Getenv("DOCKER_SOCKET")
	workDir := os.Getenv("WORK_DIR")
	if controlURL == "" || token == "" {
		log.Fatal("CONTROL_PLANE_URL と AGENT_TOKEN が必要です")
	}
	if socket == "" {
		socket = "/var/run/docker.sock"
	}
	if workDir == "" {
		workDir = "/var/lib/docker-paas/builds"
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("agent を開始します")
	if err := agent.New(controlURL, token, socket, workDir).Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}

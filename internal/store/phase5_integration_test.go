package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"docker-paas/internal/jobspec"
	"docker-paas/internal/validate"
)

func TestHostnamesAndPublish(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	isolateApplications(t, s)
	connectStandalone(t, s)

	localPort := onLocal(t, s, sampleInput(80))
	localPort.Name = "port-80"
	if _, _, _, err := s.CreateApplication(ctx, localPort); err == nil {
		t.Fatal("local port 80 accepted")
	} else if ve, ok := validate.AsError(err); !ok || ve.Code != "invalid_port" {
		t.Fatalf("local port 80: %v", err)
	}

	app := mustCreate(t, s)
	if _, err := s.AddApplicationHostname(ctx, app.ID, "app.example.com"); !errors.Is(err, ErrJobActive) {
		t.Fatalf("create job active: %v", err)
	}
	deployed := mustClaim(t, s)
	if err := finishJob(t, s, deployed.ID, JobResult{Status: "failed", Error: "build failed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddApplicationHostname(ctx, app.ID, "App.Example.COM"); err != nil {
		t.Fatal(err)
	}
	got := mustApplication(t, s, app.ID)
	if len(got.Hostnames) != 1 || got.Hostnames[0] != "app.example.com" {
		t.Fatalf("idle list %+v", got.Hostnames)
	}
	if _, err := s.AddAdminHostname(ctx, "app.example.com"); !errors.Is(err, ErrHostnameInUse) {
		t.Fatalf("admin reused app hostname: %v", err)
	}
	if _, err := s.AddAdminHostname(ctx, "admin.example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddApplicationHostname(ctx, app.ID, "admin.example.com"); !errors.Is(err, ErrHostnameInUse) {
		t.Fatalf("app reused admin hostname: %v", err)
	}

	if _, _, _, err := s.Redeploy(ctx, app.ID); err != nil {
		t.Fatal(err)
	}
	redeploy := mustClaim(t, s)
	var deploy jobspec.Deploy
	if err := json.Unmarshal(redeploy.Payload, &deploy); err != nil {
		t.Fatal(err)
	}
	if deploy.Network != "docker-paas" || len(deploy.Hostnames) != 1 || deploy.Hostnames[0] != "app.example.com" {
		t.Fatalf("deploy payload %+v", deploy)
	}
	image := "docker-paas/app-" + app.ID + ":" + redeploy.DeploymentID
	if err := finishJob(t, s, redeploy.ID, JobResult{Status: "succeeded", ContainerID: "cid-1", ImageRef: image, Logs: "up"}); err != nil {
		t.Fatal(err)
	}

	change, err := s.AddApplicationHostname(ctx, app.ID, "www.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if change.Job == nil || change.Job.Type != "publish" {
		t.Fatalf("publish job %+v", change)
	}
	got = mustApplication(t, s, app.ID)
	if len(got.Hostnames) != 1 || got.Hostnames[0] != "app.example.com" {
		t.Fatalf("list changed before publish %+v", got.Hostnames)
	}
	if _, err := s.AddApplicationHostname(ctx, app.ID, "other.example.com"); !errors.Is(err, ErrJobActive) {
		t.Fatalf("job active: %v", err)
	}

	published := mustClaim(t, s)
	if published.Type != "publish" {
		t.Fatalf("%+v", published)
	}
	var payload jobspec.Publish
	if err := json.Unmarshal(published.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.ImageRef != image || payload.Network != "docker-paas" || len(payload.Hostnames) != 2 {
		t.Fatalf("%+v", payload)
	}
	if err := finishJob(t, s, published.ID, JobResult{Status: "failed", Error: "missing image"}); err != nil {
		t.Fatal(err)
	}
	got = mustApplication(t, s, app.ID)
	if len(got.Hostnames) != 1 || got.ObservedStatus != "running" || got.ContainerID != "cid-1" {
		t.Fatalf("failed publish changed state %+v", got)
	}

	if _, err := s.AddApplicationHostname(ctx, app.ID, "www.example.com"); err != nil {
		t.Fatal(err)
	}
	published = mustClaim(t, s)
	if err := finishJob(t, s, published.ID, JobResult{Status: "succeeded", ContainerID: "cid-2", ImageRef: image, Logs: "republish"}); err != nil {
		t.Fatal(err)
	}
	got = mustApplication(t, s, app.ID)
	if len(got.Hostnames) != 2 || got.ContainerID != "cid-2" || got.ImageRef != image {
		t.Fatalf("publish success %+v", got)
	}

	change, err = s.DeleteApplicationHostname(ctx, app.ID, "www.example.com")
	if err != nil || change.Job == nil {
		t.Fatalf("delete publish %+v %v", change, err)
	}
	published = mustClaim(t, s)
	if err := finishJob(t, s, published.ID, JobResult{Status: "failed", Error: "start", ObservedStatus: "missing"}); err != nil {
		t.Fatal(err)
	}
	got = mustApplication(t, s, app.ID)
	if got.ObservedStatus != "missing" || got.ContainerID != "" || len(got.Hostnames) != 2 {
		t.Fatalf("missing publish %+v", got)
	}
}

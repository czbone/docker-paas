package store

import "docker-paas/internal/id"

func newID() string { return id.New() }

func validID(s string) bool { return id.Valid(s) }

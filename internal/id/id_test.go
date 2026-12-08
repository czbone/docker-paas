package id

import "testing"

func TestNewValid(t *testing.T) {
	got := New()
	if !Valid(got) {
		t.Fatalf("New() = %q, not valid", got)
	}
	name, err := ContainerName(got)
	if err != nil {
		t.Fatal(err)
	}
	if name != "docker-paas-app-"+got {
		t.Fatalf("container name %q", name)
	}
	image, err := ImageRef(got, New())
	if err != nil {
		t.Fatal(err)
	}
	if image == "" {
		t.Fatal("empty image")
	}
}

func TestRejectsUnsafeIDs(t *testing.T) {
	for _, id := range []string{"", "../x", "ABC", "not-a-uuid", "docker-paas-app-x"} {
		if Valid(id) {
			t.Fatalf("accepted %q", id)
		}
		if _, err := ContainerName(id); err == nil {
			t.Fatalf("container name accepted %q", id)
		}
	}
}

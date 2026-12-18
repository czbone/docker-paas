package secretbox

import "testing"

func TestSealOpen(t *testing.T) {
	packed, err := Seal("test-key", "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open("test-key", packed)
	if err != nil || got != "s3cret" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := Open("other-key", packed); err == nil {
		t.Fatal("opened with another key")
	}
}

package agent

import (
	"encoding/binary"
	"testing"
)

func TestDemuxStream(t *testing.T) {
	frame := func(stream byte, payload string) []byte {
		out := make([]byte, 8+len(payload))
		out[0] = stream
		binary.BigEndian.PutUint32(out[4:8], uint32(len(payload)))
		copy(out[8:], payload)
		return out
	}
	raw := append(frame(1, "hello"), frame(2, "warn")...)
	if got := string(demuxStream(raw)); got != "hellowarn" {
		t.Fatalf("%q", got)
	}
	if got := string(demuxStream([]byte("plain"))); got != "plain" {
		t.Fatalf("%q", got)
	}
}

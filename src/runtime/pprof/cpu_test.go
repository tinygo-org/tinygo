//go:build (darwin || linux) && scheduler.threads && (amd64 || arm64)

package pprof

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"runtime"
	"testing"
	"time"
)

func TestSetCPUProfileRate(t *testing.T) {
	for _, tc := range []struct {
		hz     int
		period int64
	}{
		{0, int64(time.Second / 100)},
		{1, int64(time.Second)},
		{500, int64(time.Second / 500)},
	} {
		runtime.SetCPUProfileRate(tc.hz)
		var buf bytes.Buffer
		if err := StartCPUProfile(&buf); err != nil {
			t.Fatal(err)
		}
		StopCPUProfile()
		if got := profilePeriod(t, buf.Bytes()); got != tc.period {
			t.Errorf("SetCPUProfileRate(%d): period %d, want %d", tc.hz, got, tc.period)
		}
	}
}

// profilePeriod returns the period field of a gzipped profile.
func profilePeriod(t *testing.T, data []byte) int64 {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		b = b[n:]
		switch key & 7 {
		case 0:
			v, n := binary.Uvarint(b)
			b = b[n:]
			if key>>3 == tagProfilePeriod {
				return int64(v)
			}
		case 2:
			l, n := binary.Uvarint(b)
			b = b[n+int(l):]
		default:
			t.Fatalf("unexpected wire type %d", key&7)
		}
	}
	t.Fatal("no period in profile")
	return 0
}

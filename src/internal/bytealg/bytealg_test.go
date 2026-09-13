package bytealg_test

import (
	"internal/bytealg"
	"testing"
)

func TestCountByte(t *testing.T) {
	data := make([]byte, 80)
	state := uint32(1)
	for i := range data {
		state = state*1664525 + 1013904223
		data[i] = byte(state >> 24)
	}

	for offset := 0; offset < 8; offset++ {
		for length := 0; length <= 64; length++ {
			value := data[offset : offset+length]
			text := string(value)
			for needle := 0; needle < 256; needle++ {
				c := byte(needle)
				want := countByteReference(value, c)
				if got := bytealg.Count(value, c); got != want {
					t.Fatalf("Count(offset=%d, length=%d, byte=%d) = %d, want %d",
						offset, length, needle, got, want)
				}
				if got := bytealg.CountString(text, c); got != want {
					t.Fatalf("CountString(offset=%d, length=%d, byte=%d) = %d, want %d",
						offset, length, needle, got, want)
				}
				if got := bytealg.CountByte32(value, c); got != want {
					t.Fatalf("CountByte32([]byte, offset=%d, length=%d, byte=%d) = %d, want %d",
						offset, length, needle, got, want)
				}
				if got := bytealg.CountByte32(text, c); got != want {
					t.Fatalf("CountByte32(string, offset=%d, length=%d, byte=%d) = %d, want %d",
						offset, length, needle, got, want)
				}
				if got := bytealg.CountByte64(value, c); got != want {
					t.Fatalf("CountByte64([]byte, offset=%d, length=%d, byte=%d) = %d, want %d",
						offset, length, needle, got, want)
				}
				if got := bytealg.CountByte64(text, c); got != want {
					t.Fatalf("CountByte64(string, offset=%d, length=%d, byte=%d) = %d, want %d",
						offset, length, needle, got, want)
				}
				if got := bytealg.CountByteScalar(value, c); got != want {
					t.Fatalf("CountByteScalar([]byte, offset=%d, length=%d, byte=%d) = %d, want %d",
						offset, length, needle, got, want)
				}
				if got := bytealg.CountByteScalar(text, c); got != want {
					t.Fatalf("CountByteScalar(string, offset=%d, length=%d, byte=%d) = %d, want %d",
						offset, length, needle, got, want)
				}
			}
		}
	}
}

func countByteReference(value []byte, needle byte) int {
	count := 0
	for _, b := range value {
		if b == needle {
			count++
		}
	}
	return count
}

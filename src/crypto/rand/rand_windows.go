package rand

import (
	"errors"
	"unsafe"
)

func init() {
	Reader = &reader{}
}

type reader struct {
}

var errRandom = errors.New("failed to obtain random data from rand_s")

const maxChunk = 1 << 30

func (r *reader) Read(b []byte) (n int, err error) {
	if len(b) == 0 {
		return
	}

	// Use the old RtlGenRandom, introduced in Windows XP.
	// Even though the documentation says it is deprecated, it is widely used
	// and probably won't go away anytime soon.
	// See for example: https://github.com/golang/go/issues/33542
	// For Windows 7 and newer, we might switch to ProcessPrng in the future
	// (which is a documented function and might be a tiny bit faster).
	for n < len(b) {
		// The length parameter is 32 bits, so fill large buffers in chunks.
		chunk := b[n:][:min(len(b)-n, maxChunk)]
		if !libc_RtlGenRandom(unsafe.Pointer(unsafe.SliceData(chunk)), uint32(len(chunk))) {
			return n, errRandom
		}
		n += len(chunk)
	}
	return n, nil
}

// This function is part of advapi32.dll, and is called SystemFunction036 for
// some reason. It's available on Windows XP and newer.
// See: https://learn.microsoft.com/en-us/windows/win32/api/ntsecapi/nf-ntsecapi-rtlgenrandom
//
//export SystemFunction036
func libc_RtlGenRandom(buf unsafe.Pointer, len uint32) bool

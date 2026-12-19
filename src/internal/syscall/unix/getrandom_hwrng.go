//go:build machine.hwrng && !rp2040

// Same targets as crypto/rand, which skips the weak rp2040 ring oscillator RNG.

package unix

import (
	"syscall"
	_ "unsafe"
)

type GetRandomFlag uintptr

const (
	GRND_NONBLOCK GetRandomFlag = 0x0001
	GRND_RANDOM   GetRandomFlag = 0x0002
)

// GetRandom reads from the hardware RNG. crypto/internal/sysrand uses it for
// the entropy of crypto/mlkem, crypto/ecdh and the other FIPS module packages.
func GetRandom(p []byte, flags GetRandomFlag) (n int, err error) {
	for n < len(p) {
		v, ok := hardwareRand()
		if !ok {
			return n, syscall.EIO
		}
		for i := 0; i < 8 && n < len(p); i++ {
			p[n] = byte(v)
			v >>= 8
			n++
		}
	}
	return n, nil
}

//go:linkname hardwareRand runtime.hardwareRand
func hardwareRand() (n uint64, ok bool)

//go:build baremetal && !qemu && platformhooks && platform.hwrng

package rand

import (
	"errors"
	_ "unsafe"
)

//go:linkname platformRand runtime.platformRand
func platformRand() (uint32, bool)

func init() {
	Reader = &reader{}
}

type reader struct{}

func (r *reader) Read(b []byte) (n int, err error) {
	if len(b) == 0 {
		return 0, nil
	}
	var randomWord uint32
	for i := range b {
		if i%4 == 0 {
			var ok bool
			randomWord, ok = platformRand()
			if !ok {
				return i, errors.New("crypto/rand: hardware RNG failed")
			}
		} else {
			randomWord >>= 8
		}
		b[i] = byte(randomWord)
	}
	return len(b), nil
}

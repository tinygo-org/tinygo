//go:build baremetal && !qemu && platformhooks && platform.hwrng

package runtime

func platformRand() (uint32, bool)

func hardwareRand() (n uint64, ok bool) {
	n1, ok1 := platformRand()
	n2, ok2 := platformRand()
	n = uint64(n1)<<32 | uint64(n2)
	ok = ok1 && ok2
	return
}

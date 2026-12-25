//go:build scheduler.cores || scheduler.threads

package runtime

// splitmix64 is the finalizer of SplitMix64, used to spread seeds.
// https://prng.di.unimi.it/splitmix64.c
func splitmix64(x uint64) uint64 {
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

//go:build (baremetal || mips || mipsle) && !tinygo.wasm && (!rp2040 || !scheduler.cores)

package runtime

const rp2040CoresAtomicFastPath = false

const rp2040AtomicsSpinlockAddress = uintptr(0)

func atomicsSpinlockBarrier() {}

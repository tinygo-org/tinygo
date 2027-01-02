//go:build scheduler.threads && (darwin || (linux && !baremetal && !tinygo.wasm))

package runtime

func SleepTicksNs(ns int64) {
	sleepTicks(nanosecondsToTicks(ns))
}

func SetSignalFutex(v uint32) {
	signalFutex.Store(v)
}

func GetSignalFutex() uint32 {
	return signalFutex.Load()
}

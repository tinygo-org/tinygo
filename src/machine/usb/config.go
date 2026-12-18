package usb

type EndpointConfig struct {
	Index          uint8
	IsIn           bool
	TxHandler      func()
	RxHandler      func([]byte)
	DelayRxHandler func([]byte) bool
	StallHandler   func(Setup) bool
	Type           uint8
}

type SetupConfig struct {
	Index   uint8
	Handler func(Setup) bool
	// ResetHandler runs after endpoint initialization for a nonzero configuration.
	// The legacy shared path also calls it for configuration zero.
	ResetHandler func()
	// StopHandler invalidates class state before endpoint release in USB IRQ context.
	// It must be repeatable and must not block, use defer, send or rearm endpoints.
	StopHandler func()
}

//go:build nintendoswitch

package machine

const deviceName = "Nintendo Switch"

func (Pin) Configure(PinConfig) {}

func (Pin) Set(bool) {}

func (Pin) Get() bool { return false }

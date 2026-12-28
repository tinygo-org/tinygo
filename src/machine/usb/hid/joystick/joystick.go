package joystick

import (
	"machine/usb"
	"machine/usb/descriptor"
	"machine/usb/hid"
)

var Joystick *joystick

type joystick struct {
	State
	rxHandlerFunc func(b []byte)
	setupFunc     func(setup usb.Setup) bool
}

func init() {
	if Joystick == nil {
		Joystick = newDefaultJoystick()
	}
}

// UseSettings overrides the Joystick settings. This function must be
// called from init().
func UseSettings(def Definitions, rxHandlerFunc func(b []byte), setupFunc func(setup usb.Setup) bool, hidDesc []byte) *joystick {
	js := &joystick{
		State: def.NewState(),
	}
	if setupFunc == nil {
		setupFunc = hid.DefaultSetupHandler
	}
	if rxHandlerFunc == nil {
		rxHandlerFunc = js.rxHandlerFunc
	}
	if len(hidDesc) == 0 {
		hidDesc = descriptor.JoystickDefaultHIDReport
	}
	class, err := descriptor.FindClassHIDType(descriptor.CDCJoystick.Configuration, descriptor.ClassHIDJoystick.Bytes())
	if err != nil {
		// TODO: some way to notify about error
		return nil
	}

	class.ClassLength(uint16(len(hidDesc)))
	descriptor.CDCJoystick.HID[2] = hidDesc

	hid.Configure(descriptor.CDCJoystick, rxHandlerFunc, setupFunc)
	Joystick = js
	return js
}

func newDefaultJoystick() *joystick {
	def := DefaultDefinitions()
	js := UseSettings(def, nil, nil, nil)
	return js
}

// Port returns the USB Joystick port.
func Port() *joystick {
	return Joystick
}

func (m *joystick) tx(b []byte) {
	hid.SendReport(b)
}

// StopTx discards reports pending on the shared HID IN endpoint.
func (m *joystick) StopTx() { hid.StopTx() }

func (m *joystick) ready() bool {
	return true
}

func (m *joystick) rxHandler(b []byte) {
	if m.rxHandlerFunc != nil {
		m.rxHandlerFunc(b)
	}
}

// to InterruptOut
func (m *joystick) SendReport(reportID byte, b []byte) {
	m.tx(append([]byte{reportID}, b...))
}

func (m *joystick) SendState() {
	b, _ := m.State.MarshalBinary()
	m.tx(b)
}

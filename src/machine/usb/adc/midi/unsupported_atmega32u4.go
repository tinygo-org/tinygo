//go:build atmega32u4

package midi

// This package uses one endpoint number for both directions, which the ATmega32U4 cannot do.
var _ = usb_midi_is_not_supported_on_the_atmega32u4

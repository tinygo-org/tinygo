//go:build avr && atmega

package machine

import "testing"

// Verifies the CPOL/CPHA selection for each SPI mode. AVR SPI mode 2 must set
// CPOL (clock idle high) and clear CPHA (sample on falling edge); a wrong
// mapping makes mode 2 behave like mode 1. See issue #6727.
func TestSPIModeBits(t *testing.T) {
	tests := []struct {
		mode uint8
		cpol bool
		cpha bool
	}{
		{Mode0, false, false},
		{Mode1, false, true},
		{Mode2, true, false},
		{Mode3, true, true},
	}
	for _, tt := range tests {
		cpol, cpha := spiModeBits(tt.mode)
		if cpol != tt.cpol || cpha != tt.cpha {
			t.Errorf("spiModeBits(%d) = (cpol=%v, cpha=%v), want (cpol=%v, cpha=%v)",
				tt.mode, cpol, cpha, tt.cpol, tt.cpha)
		}
	}
}

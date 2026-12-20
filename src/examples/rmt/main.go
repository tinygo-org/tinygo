// Drives a strip of WS2812 LEDs with the RMT peripheral. See the board files
// for the pin.
package main

import (
	"machine/rmt"
	"time"
)

const numLEDs = 30

// WS2812 bit timing at 100 ns per tick (WS2812B datasheet, "Data transfer time").
var (
	bit0 = rmt.NewSymbol(true, 4, false, 9)
	bit1 = rmt.NewSymbol(true, 8, false, 5)
)

func main() {
	ch := rmt.Channel0
	err := ch.Configure(rmt.Config{
		Pin:        pin,
		Resolution: 10_000_000,
	})
	if err != nil {
		println("could not configure RMT:", err.Error())
		return
	}

	// GRB order, 3 bytes per LED.
	buf := make([]byte, numLEDs*3)
	for step := 0; ; step++ {
		for i := 0; i < numLEDs; i++ {
			r, g, b := wheel(byte(i*256/numLEDs + step))
			buf[i*3+0] = g
			buf[i*3+1] = r
			buf[i*3+2] = b
		}
		if err := ch.WriteBits(buf, bit0, bit1); err != nil {
			println("write error:", err.Error())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// wheel maps 0-255 to a color around the hue circle at low brightness.
func wheel(pos byte) (r, g, b byte) {
	switch {
	case pos < 85:
		return (255 - pos*3) / 8, pos * 3 / 8, 0
	case pos < 170:
		pos -= 85
		return 0, (255 - pos*3) / 8, pos * 3 / 8
	default:
		pos -= 170
		return pos * 3 / 8, 0, (255 - pos*3) / 8
	}
}

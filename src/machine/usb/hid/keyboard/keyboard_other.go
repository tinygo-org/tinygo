//go:build !avr

package keyboard

func asciiKeycode(i uint16) Keycode    { return ascii[i] }
func iso88591Keycode(i uint16) Keycode { return iso88591[i] }

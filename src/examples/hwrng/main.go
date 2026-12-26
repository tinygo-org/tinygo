// Command hwrng prints 2048 words from machine.GetRNG and their distribution.
package main

import (
	"machine"
	"time"
)

const words = 2048

var (
	byteCount [256]uint32
	bitCount  [32]uint32
)

func main() {
	time.Sleep(2 * time.Second)

	println("hwrng: reading", words, "words")
	errors := 0
	for i := 0; i < words; i++ {
		v, err := machine.GetRNG()
		if err != nil {
			errors++
			continue
		}
		printHex(v)
		if i%8 == 7 {
			println()
		} else {
			print(" ")
		}
		for b := 0; b < 4; b++ {
			byteCount[uint8(v>>(8*b))]++
		}
		for b := 0; b < 32; b++ {
			bitCount[b] += (v >> b) & 1
		}
	}
	println("errors:", errors)
	if errors == words {
		println("hwrng: no words read")
		halt()
	}

	n := uint32(words-errors) * 4
	println("byte histogram,", n, "bytes, expected", n/256, "per value:")
	for i, c := range byteCount {
		print(c)
		if i%16 == 15 {
			println()
		} else {
			print(" ")
		}
	}

	println("ones per bit, expected", n/8, "per bit:")
	for b := 31; b >= 0; b-- {
		print(bitCount[b])
		if b%8 == 0 {
			println()
		} else {
			print(" ")
		}
	}

	// Pearson's chi-square over 256 byte values, 255 degrees of freedom.
	// About 98% of good samples fall between 205 and 310.
	var chi2 float32
	expected := float32(n) / 256
	for _, c := range byteCount {
		d := float32(c) - expected
		chi2 += d * d / expected
	}
	println("chi-square:", int(chi2))
	halt()
}

func halt() {
	for {
		time.Sleep(time.Hour)
	}
}

func printHex(v uint32) {
	const digits = "0123456789abcdef"
	var buf [8]byte
	for i := 7; i >= 0; i-- {
		buf[i] = digits[v&0xf]
		v >>= 4
	}
	print(string(buf[:]))
}

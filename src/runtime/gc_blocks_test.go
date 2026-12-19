//go:build gc.conservative || gc.precise

package runtime_test

// BenchmarkGCStateFill measures how alloc and free set and clear the block
// states of an object.
//
// Each op clears and sets an object of the given number of blocks at all four
// alignments within its state bytes. "each" writes one block at a time, and
// "bytes" uses setBlockStates, which writes each state byte with one store.
//
// On native or wasip1:
//
//	tinygo test -gc=precise -bench=GCStateFill -run='^$' runtime
//	tinygo test -target=wasip1 -bench=GCStateFill -run='^$' runtime
//
// On a board, build the test with the flags embedded, flash it with the
// board's flash tool and read the serial port. -o always writes an ELF file,
// so convert it first. UF2 boards need the binary packed into a UF2 file.
//
//	tinygo test -c -o statefill.elf -target=arduino-uno-r4-wifi -bench=GCStateFill -run='^$' runtime
//	llvm-objcopy -O binary statefill.elf statefill.bin
//	bossac --port=<port> -U -e -w statefill.bin -R
//	tinygo monitor -port=<port>
//
// Without -run='^$' the other runtime tests run first and may not fit in the
// heap.

import (
	"runtime"
	"strconv"
	"testing"
)

var stateFillSizes = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 16, 24, 32, 64, 128}

func TestGCSetBlockStates(t *testing.T) {
	if align, n, block, ok := runtime.GCCheckSetBlockStates(13); !ok {
		t.Errorf("setBlockStates at alignment %d, length %d: block %d has the wrong state", align, n, block)
	}
}

func TestGCStackDeadFrame(t *testing.T) {
	if failure := runtime.GCStackDeadFrameProbe(); failure != "" {
		t.Fatal(failure)
	}
}

func BenchmarkGCStateFill(b *testing.B) {
	for _, n := range stateFillSizes {
		for _, each := range []bool{true, false} {
			name := "bytes"
			if each {
				name = "each"
			}
			b.Run(strconv.Itoa(n)+"/"+name, func(b *testing.B) {
				b.ResetTimer()
				runtime.GCStateFill(n, each, b.N)
			})
		}
	}
}

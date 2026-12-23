package main

import "bytes"

// A table of null-terminated names, read in small chunks like an ELF string table.
var table = []byte("\x00.text\x00.rodata\x00.data\x00.bss\x00.symtab\x00.strtab\x00")

var scratch [4]byte

func readAt(buf []byte, off int) []byte {
	if off >= len(table) {
		return nil
	}
	return buf[:copy(buf, table[off:])]
}

//go:noinline
func strEquals(start int, s string) bool {
	for off := start; off < len(table); {
		chunk := readAt(scratch[:min(len(scratch), len(s)+1)], off)
		if len(chunk) == 0 {
			return false
		}
		end := bytes.IndexByte(chunk, 0)
		if end >= 0 {
			chunk = chunk[:end]
		}
		if len(chunk) > len(s) || string(chunk) != s[:len(chunk)] {
			return false
		}
		s = s[len(chunk):]
		if end >= 0 {
			return s == ""
		}
		off += len(chunk)
	}
	return false
}

func main() {
	names := []string{".text", ".rodata", ".data", ".bss", ".symtab", ".strtab", ".debug"}
	for _, name := range names {
		found := -1
		for off := 1; off < len(table); off++ {
			if table[off-1] == 0 && strEquals(off, name) {
				found = off
				break
			}
		}
		println(name, found)
	}
}

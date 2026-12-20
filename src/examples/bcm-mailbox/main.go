// Prints VideoCore firmware, board, memory, clock, voltage and display
// information from the mailbox property interface.
// https://github.com/raspberrypi/firmware/wiki/Mailbox-property-interface
package main

import (
	"device/bcm"
	"fmt"
)

func main() {
	if v, ok := get(0x00000001, nil, 1); ok {
		fmt.Printf("firmware revision  %d\n", v[0])
	}
	if v, ok := get(0x00010001, nil, 1); ok {
		fmt.Printf("board model        %d\n", v[0])
	}
	if v, ok := get(0x00010002, nil, 1); ok {
		fmt.Printf("board revision     %#x\n", v[0])
	}
	if v, ok := get(0x00010003, nil, 2); ok {
		fmt.Printf("MAC address        %02x:%02x:%02x:%02x:%02x:%02x\n",
			byte(v[0]), byte(v[0]>>8), byte(v[0]>>16), byte(v[0]>>24), byte(v[1]), byte(v[1]>>8))
	}
	if v, ok := get(0x00010004, nil, 2); ok {
		fmt.Printf("serial             %08x%08x\n", v[1], v[0])
	}
	if v, ok := get(0x00010005, nil, 2); ok {
		fmt.Printf("ARM memory         base %#08x size %d MiB\n", v[0], v[1]>>20)
	}
	if v, ok := get(0x00010006, nil, 2); ok {
		fmt.Printf("VC memory          base %#08x size %d MiB\n", v[0], v[1]>>20)
	}
	if v, ok := get(0x00060001, nil, 1); ok {
		fmt.Printf("DMA channels       %#04x\n", v[0])
	}

	fmt.Printf("clock     current        min        max   measured (Hz)\n")
	clocks := []string{1: "EMMC", "UART", "ARM", "CORE", "V3D", "H264", "ISP", "SDRAM", "PIXEL", "PWM"}
	for id := uint32(1); id < uint32(len(clocks)); id++ {
		fmt.Printf("%-6s", clocks[id])
		for _, tag := range []uint32{0x00030002, 0x00030007, 0x00030004, 0x00030047} {
			if v, ok := get(tag, []uint32{id}, 2); ok {
				fmt.Printf(" %10d", v[1])
			} else {
				fmt.Printf(" %10s", "-")
			}
		}
		fmt.Printf("\n")
	}

	voltages := []string{1: "core", "sdram_c", "sdram_p", "sdram_i"}
	for id := uint32(1); id < uint32(len(voltages)); id++ {
		if v, ok := get(0x00030003, []uint32{id}, 2); ok {
			fmt.Printf("voltage %-10s %d uV\n", voltages[id], v[1])
		}
	}
	if v, ok := get(0x00030006, []uint32{0}, 2); ok {
		fmt.Printf("temperature        %d.%03d C\n", v[1]/1000, v[1]%1000)
	}
	if v, ok := get(0x0003000a, []uint32{0}, 2); ok {
		fmt.Printf("max temperature    %d.%03d C\n", v[1]/1000, v[1]%1000)
	}
	if v, ok := get(0x00030046, []uint32{0}, 1); ok {
		fmt.Printf("throttled          %#x\n", v[0])
	}

	if v, ok := get(0x00040003, nil, 2); ok {
		fmt.Printf("display size       %dx%d\n", v[0], v[1])
	}
	if v, ok := get(0x00040004, nil, 2); ok {
		fmt.Printf("virtual size       %dx%d\n", v[0], v[1])
	}
	if v, ok := get(0x00040005, nil, 1); ok {
		fmt.Printf("depth              %d bpp\n", v[0])
	}
	if v, ok := get(0x00040008, nil, 1); ok {
		fmt.Printf("pitch              %d bytes\n", v[0])
	}
	fmt.Printf("done\n")
}

// get sends one property tag with req in its value buffer and returns n words
// of the response.
func get(tag uint32, req []uint32, n int) ([]uint32, bool) {
	size := n
	if len(req) > size {
		size = len(req)
	}
	buf := make([]uint32, 6+size)
	buf[2] = tag
	buf[3] = uint32(size * 4)
	copy(buf[5:], req)
	if err := bcm.Mailbox0.Property(buf); err != nil {
		return nil, false
	}
	// Bit 31 marks a response, the rest is the length of the value.
	if buf[4]&(1<<31) == 0 || buf[4]&^(1<<31) == 0 {
		return nil, false
	}
	return buf[5 : 5+n], true
}

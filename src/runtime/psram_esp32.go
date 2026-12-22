//go:build esp32 && machine.psram

package runtime

// Quad PSRAM on ESP32-D0WD modules such as the WROVER and on the ESP32-PICO-V3-02.
// Order and values follow ESP-IDF components/esp_psram/esp32/esp_psram_impl_quad.c,
// mode PSRAM_CACHE_F80M_S80M.

import (
	"device/esp"
	"device/xtensa"
	"unsafe"
)

const psramAddr = 0x3F800000 // ORIGIN(PSRAM) in targets/esp32.ld, ESP32 TRM v5.8 section 4.3.2.2

// Chip packages, from ESP-IDF soc/esp32/include/soc/efuse_defs.h.
const (
	psramPkgD0WDQ6   = 0
	psramPkgD0WDQ5   = 1
	psramPkgPICOV302 = 6
)

// Pins set by psramSelectPins for the current chip package.
var (
	psramCSPin  uint32
	psramClkPin uint32
	flashCSPin  uint32
	spiQPin     uint32
	spiDPin     uint32
	spiHDPin    uint32
	spiWPPin    uint32
)

// GPIO matrix signals, from ESP-IDF soc/esp32/include/soc/gpio_sig_map.h.
const (
	sigSPICLK  = 0
	sigSPIQ    = 1
	sigSPID    = 2
	sigSPIHD   = 3
	sigSPIWP   = 4
	sigSPICS0  = 5
	sigSPICS1  = 6
	sigGPIOOut = 256
)

// PSRAM chip commands and ID fields.
const (
	psramExitQuad   = 0xF5
	psramReadID     = 0x9F
	psramEnterQuad  = 0x35
	psramGoodDie    = 0x5D
	psramReadQuad   = 0xEB
	psramWriteQuad  = 0x38
	psramReadWait   = 5 // wait cycles of psramReadQuad
	matrixWait      = 2 // extra wait cycles at 80MHz for the GPIO matrix delay
	psram32MbitVer0 = 0x20
)

// Reasons why PSRAM is off.
const (
	psramOK = iota
	psramWrongPackage
	psramOldChip
	psramFlashPins
	psramNoChip
	psramOldPSRAM
	psramBadReadBack
	psramUnknownSize
	psramMapFailed
)

var psramSize uint32

//export rom_gpio_matrix_out
func romMatrixOut(gpio, signal, invertOut, invertEnable uint32)

//export rom_gpio_matrix_in
func romMatrixIn(gpio, signal, invert uint32)

//export esp_rom_spiflash_config_clk
func romSPIClock(divider, port uint32) int32

//export ets_efuse_get_spiconfig
func romFlashPins() uint32

//export cache_sram_mmu_set_rom
func romCacheSRAMMap(cpu, pid, vaddr, paddr, pageKB, pages uint32) int32

// Extra wait cycles the ROM flash functions add: [0] SPI0, [1] SPI1.
//
//go:extern g_rom_spiflash_dummy_len_plus
var romExtraWait [2]uint8

// initPSRAM maps the PSRAM at psramAddr. It runs from IRAM with interrupts off,
// because it changes SPI0, which also reads the flash.
func initPSRAM() string {
	state := xtensa.DisableInterrupts()
	reason := psramStart()
	xtensa.EnableInterrupts(state)
	if reason != psramOK {
		return psramReasonText(reason)
	}
	return checkPSRAMSize(uintptr(psramSize))
}

func psramReasonText(reason uint8) string {
	switch reason {
	case psramWrongPackage:
		return "chip package does not support PSRAM"
	case psramOldChip:
		return "chip revision is below 3"
	case psramFlashPins:
		return "flash does not use the default pins"
	case psramNoChip:
		return "no PSRAM found"
	case psramOldPSRAM:
		return "32Mbit PSRAM version 0 is not supported"
	case psramBadReadBack:
		return "read back test failed"
	case psramUnknownSize:
		return "unknown size in the PSRAM ID"
	case psramMapFailed:
		return "memory map failed"
	default:
		return "unknown reason"
	}
}

// psramPackage returns the chip package from eFuse. See ESP-IDF hal/esp32/efuse_hal.c.
func psramPackage() uint32 {
	return ((esp.EFUSE.BLK0_RDATA3.Get()&esp.EFUSE_BLK0_RDATA3_RD_CHIP_PACKAGE_4BIT_Msk)>>esp.EFUSE_BLK0_RDATA3_RD_CHIP_PACKAGE_4BIT_Pos)<<3 | ((esp.EFUSE.BLK0_RDATA3.Get() & esp.EFUSE_BLK0_RDATA3_RD_CHIP_PACKAGE_Msk) >> esp.EFUSE_BLK0_RDATA3_RD_CHIP_PACKAGE_Pos)
}

// psramPinUsed reports whether pin is used by PSRAM on the current chip package.
func psramPinUsed(pin uint32) bool {
	if psramPackage() == psramPkgPICOV302 {
		return pin == 9 || pin == 10 || pin == 16 || pin == 17 || pin == 18 || pin == 23
	}
	return pin == 9 || pin == 10 || pin == 16 || pin == 17
}

// psramSelectPins sets the flash and PSRAM pins of the chip package. The PICO-V3-02
// has its own flash pins and shares the data pins between flash and PSRAM.
//
//go:section .iram.psram
func psramSelectPins(pkg uint32) uint8 {
	switch pkg {
	case psramPkgD0WDQ6, psramPkgD0WDQ5:
		if romFlashPins() != 0 {
			return psramFlashPins
		}
		psramCSPin = 16
		psramClkPin = 17
		flashCSPin = 11
		spiQPin = 7
		spiDPin = 8
		spiHDPin = 9
		spiWPPin = 10
	case psramPkgPICOV302:
		// The PICO-V3-02 stores the shared flash and PSRAM data pins in eFuse.
		// CS and CLK of the PSRAM and the flash WP pin are fixed in the package.
		r3 := esp.EFUSE.BLK0_RDATA3.Get()
		r5 := esp.EFUSE.BLK0_RDATA5.Get()
		psramCSPin = 9
		psramClkPin = 10
		flashCSPin = (r5 & esp.EFUSE_BLK0_RDATA5_RD_SPI_PAD_CONFIG_CS0_Msk) >> esp.EFUSE_BLK0_RDATA5_RD_SPI_PAD_CONFIG_CS0_Pos
		spiQPin = (r5 & esp.EFUSE_BLK0_RDATA5_RD_SPI_PAD_CONFIG_Q_Msk) >> esp.EFUSE_BLK0_RDATA5_RD_SPI_PAD_CONFIG_Q_Pos
		spiDPin = (r5 & esp.EFUSE_BLK0_RDATA5_RD_SPI_PAD_CONFIG_D_Msk) >> esp.EFUSE_BLK0_RDATA5_RD_SPI_PAD_CONFIG_D_Pos
		spiHDPin = (r3 & esp.EFUSE_BLK0_RDATA3_RD_SPI_PAD_CONFIG_HD_Msk) >> esp.EFUSE_BLK0_RDATA3_RD_SPI_PAD_CONFIG_HD_Pos
		spiWPPin = 18
	default:
		return psramWrongPackage
	}
	return psramOK
}

//go:section .iram.psram
func psramStart() uint8 {
	// Chip package and revision. See ESP-IDF hal/esp32/efuse_hal.c.
	pkg := psramPackage()
	if pkg != psramPkgD0WDQ6 && pkg != psramPkgD0WDQ5 && pkg != psramPkgPICOV302 {
		return psramWrongPackage
	}
	if !esp.EFUSE.BLK0_RDATA3.HasBits(esp.EFUSE_BLK0_RDATA3_RD_CHIP_VER_REV1) || !esp.EFUSE.BLK0_RDATA5.HasBits(esp.EFUSE_BLK0_RDATA5_RD_CHIP_VER_REV2) ||
		esp.APB_CTRL.DATE.Get()>>31 == 0 {
		return psramOldChip
	}
	if reason := psramSelectPins(pkg); reason != psramOK {
		return reason
	}

	esp.SPI0.EXT3.Set(1)
	esp.SPI1.USER.ClearBits(esp.SPI_USER_USR_PREP_HOLD)
	psramSPI1Init()

	romMatrixOut(psramClkPin, sigSPICLK, 0, 0)

	psramPins(pkg)
	reason := psramTalk()
	if reason != psramOK {
		psramRelease()
	}
	return reason
}

// psramRelease gives the PSRAM clock and select pins back as plain GPIO pins.
//
//go:section .iram.psram
func psramRelease() {
	romMatrixOut(psramClkPin, sigGPIOOut, 0, 0)
	romMatrixOut(psramCSPin, sigGPIOOut, 0, 0)
}

// psramTalk reads the ID, switches the PSRAM to quad mode and maps it.
//
//go:section .iram.psram
func psramTalk() uint8 {
	// Exit quad mode, because the PSRAM keeps its power over a restart.
	psramCommand(&psramCmd{tx: psramExitQuad, txBits: 8, quad: true})

	// Read the ID. Some 16Mbit chips answer wrong the first time.
	read := psramCmd{cmd: psramReadID, cmdBits: 8, addrBits: 24, waitBits: matrixWait, rxBits: 64}
	id, _ := psramCommand(&read)
	if byte(id>>8) != psramGoodDie {
		id, _ = psramCommand(&read)
		if byte(id>>8) != psramGoodDie {
			return psramNoChip
		}
	}
	eid := byte(id >> 16)
	if eid == psram32MbitVer0 {
		return psramOldPSRAM
	}

	psramSelectTiming()

	psramCommand(&psramCmd{addr: psramEnterQuad << 24, addrBits: 8})

	// Size codes 0, 1 and 2 are 2MB, 4MB and 8MB, see ESP-IDF PSRAM_EID_SIZE. 8MB
	// chips are used as 4MB. No switch here: its lookup table would be in flash.
	sizeCode := (eid >> 5) & 7
	if sizeCode > 2 {
		return psramUnknownSize
	}
	psramSize = 4 << 20
	if sizeCode == 0 {
		psramSize = 2 << 20
	}
	psramCacheInit()
	if romCacheSRAMMap(0, 0, psramAddr, 0, 32, psramSize>>15) != 0 {
		return psramMapFailed
	}

	// Writes can be lost without an error when the timing is wrong. The offset
	// in each word also finds a wrong size, because a mirror overwrites lower words.
	for off := uint32(0); off < psramSize; off += 1024 {
		*(*uint32)(unsafe.Pointer(uintptr(psramAddr + off))) = off
	}
	for off := uint32(0); off < psramSize; off += 1024 {
		if *(*uint32)(unsafe.Pointer(uintptr(psramAddr + off))) != off {
			return psramBadReadBack
		}
	}
	return psramOK
}

//go:section .iram.psram
func psramSPI1Init() {
	spi := esp.SPI1
	spi.SLAVE.ClearBits(1 << 9) // transfer done interrupt
	spi.PIN.ClearBits(esp.SPI_PIN_CK_IDLE_EDGE)
	spi.USER.ClearBits(esp.SPI_USER_CK_OUT_EDGE)
	spi.CTRL.ClearBits(esp.SPI_CTRL_WR_BIT_ORDER)
	spi.CTRL.ClearBits(esp.SPI_CTRL_RD_BIT_ORDER)
	spi.USER.ClearBits(esp.SPI_USER_DOUTDIN)
	spi.USER1.Set(0)
	spi.SLAVE.ClearBits(esp.SPI_SLAVE_MODE)
	psramClearBuffer()
	spi.USER.ClearBits(esp.SPI_USER_CS_HOLD) // no select hold or setup time with the delayed clock
	spi.USER.ClearBits(esp.SPI_USER_CS_SETUP)
}

//go:section .iram.psram
func psramClearBuffer() {
	for i := range esp.SPI1.W {
		esp.SPI1.W[i].Set(0)
	}
}

// psramSelectTiming sets the select hold and setup time of SPI0 and SPI1 for the normal clock.
// Hold time 1 is for 80MHz PSRAM, see ESP-IDF PSRAM_CS_HOLD_TIME.
//
//go:section .iram.psram
func psramSelectTiming() {
	esp.SPI1.USER.SetBits(esp.SPI_USER_CS_HOLD)
	esp.SPI1.USER.SetBits(esp.SPI_USER_CS_SETUP)
	esp.SPI1.CTRL2.ReplaceBits(1, esp.SPI_CTRL2_HOLD_TIME_Msk>>esp.SPI_CTRL2_HOLD_TIME_Pos, esp.SPI_CTRL2_HOLD_TIME_Pos)
	esp.SPI1.CTRL2.ClearBits(esp.SPI_CTRL2_SETUP_TIME_Msk)
	esp.SPI0.USER.SetBits(esp.SPI_USER_CS_HOLD)
	esp.SPI0.USER.SetBits(esp.SPI_USER_CS_SETUP)
	esp.SPI0.CTRL2.ReplaceBits(1, esp.SPI_CTRL2_HOLD_TIME_Msk>>esp.SPI_CTRL2_HOLD_TIME_Pos, esp.SPI_CTRL2_HOLD_TIME_Pos)
	esp.SPI0.CTRL2.ClearBits(esp.SPI_CTRL2_SETUP_TIME_Msk)
}

// psramPins connects flash and PSRAM signals, with SPI0 and SPI1 at 80MHz.
//
//go:section .iram.psram
func psramPins(pkg uint32) {
	// Wait cycles of the current flash read mode, see ESP-IDF psram_gpio_config.
	flashWait := uint32(7)
	if esp.SPI0.CTRL.HasBits(esp.SPI_CTRL_FREAD_QIO) {
		flashWait = 3
	} else if esp.SPI0.CTRL.HasBits(esp.SPI_CTRL_FREAD_DIO) {
		flashWait = 1
		esp.SPI0.USER1.ReplaceBits(27, esp.SPI_USER1_USR_ADDR_BITLEN_Msk>>esp.SPI_USER1_USR_ADDR_BITLEN_Pos, esp.SPI_USER1_USR_ADDR_BITLEN_Pos)
	}
	romExtraWait[0] = matrixWait
	romExtraWait[1] = matrixWait
	esp.SPI0.USER1.ReplaceBits(flashWait+matrixWait, esp.SPI_USER1_USR_DUMMY_CYCLELEN_Msk>>esp.SPI_USER1_USR_DUMMY_CYCLELEN_Pos, esp.SPI_USER1_USR_DUMMY_CYCLELEN_Pos)
	romSPIClock(1, 0)
	romSPIClock(1, 1)
	if pkg == psramPkgPICOV302 {
		esp.IO_MUX.GPIO6.ReplaceBits(3, esp.IO_MUX_GPIO16_FUN_DRV_Msk>>esp.IO_MUX_GPIO16_FUN_DRV_Pos, esp.IO_MUX_GPIO16_FUN_DRV_Pos)
		esp.IO_MUX.GPIO10.ReplaceBits(3, esp.IO_MUX_GPIO16_FUN_DRV_Msk>>esp.IO_MUX_GPIO16_FUN_DRV_Pos, esp.IO_MUX_GPIO16_FUN_DRV_Pos)
	} else {
		esp.IO_MUX.GPIO6.ReplaceBits(3, esp.IO_MUX_GPIO16_FUN_DRV_Msk>>esp.IO_MUX_GPIO16_FUN_DRV_Pos, esp.IO_MUX_GPIO16_FUN_DRV_Pos)
		esp.IO_MUX.GPIO17.ReplaceBits(3, esp.IO_MUX_GPIO16_FUN_DRV_Msk>>esp.IO_MUX_GPIO16_FUN_DRV_Pos, esp.IO_MUX_GPIO16_FUN_DRV_Pos)
	}
	esp.SPI0.USER.SetBits(esp.SPI_USER_USR_DUMMY)

	romMatrixOut(flashCSPin, sigSPICS0, 0, 0)
	romMatrixOut(psramCSPin, sigSPICS1, 0, 0)
	romMatrixOut(spiQPin, sigSPIQ, 0, 0)
	romMatrixIn(spiQPin, sigSPIQ, 0)
	romMatrixOut(spiDPin, sigSPID, 0, 0)
	romMatrixIn(spiDPin, sigSPID, 0)
	romMatrixOut(spiWPPin, sigSPIWP, 0, 0)
	romMatrixIn(spiWPPin, sigSPIWP, 0)
	romMatrixOut(spiHDPin, sigSPIHD, 0, 0)
	romMatrixIn(spiHDPin, sigSPIHD, 0)

	// Flash clock from the IO MUX (function 1), the rest through the GPIO matrix (function 2).
	esp.IO_MUX.GPIO6.ReplaceBits(1, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
	esp.IO_MUX.GPIO11.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
	esp.IO_MUX.GPIO16.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
	esp.IO_MUX.GPIO17.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
	if pkg == psramPkgPICOV302 {
		esp.IO_MUX.GPIO9.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
		esp.IO_MUX.GPIO10.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
		esp.IO_MUX.GPIO18.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
		esp.IO_MUX.GPIO23.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
	} else {
		esp.IO_MUX.GPIO7.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
		esp.IO_MUX.GPIO8.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
		esp.IO_MUX.GPIO9.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
		esp.IO_MUX.GPIO10.ReplaceBits(2, esp.IO_MUX_GPIO16_MCU_SEL_Msk>>esp.IO_MUX_GPIO16_MCU_SEL_Pos, esp.IO_MUX_GPIO16_MCU_SEL_Pos)
	}
}

// psramCacheInit sets the PSRAM read and write commands of the cache.
//
//go:section .iram.psram
func psramCacheInit() {
	spi := esp.SPI0
	spi.DATE.ClearBits(1<<31 | 1<<30) // same 80MHz clock for flash and PSRAM, as ESP-IDF

	spi.CACHE_SCTRL.ClearBits(esp.SPI_CACHE_SCTRL_USR_SRAM_DIO)
	spi.CACHE_SCTRL.SetBits(esp.SPI_CACHE_SCTRL_USR_SRAM_QIO)
	spi.CACHE_SCTRL.SetBits(esp.SPI_CACHE_SCTRL_CACHE_SRAM_USR_RCMD)
	spi.CACHE_SCTRL.SetBits(esp.SPI_CACHE_SCTRL_CACHE_SRAM_USR_WCMD)
	spi.CACHE_SCTRL.ReplaceBits(23, esp.SPI_CACHE_SCTRL_SRAM_ADDR_BITLEN_Msk>>esp.SPI_CACHE_SCTRL_SRAM_ADDR_BITLEN_Pos, esp.SPI_CACHE_SCTRL_SRAM_ADDR_BITLEN_Pos)
	spi.CACHE_SCTRL.SetBits(esp.SPI_CACHE_SCTRL_USR_RD_SRAM_DUMMY)
	spi.SRAM_DRD_CMD.ReplaceBits(7, esp.SPI_SRAM_DRD_CMD_CACHE_SRAM_USR_RD_CMD_BITLEN_Msk>>esp.SPI_SRAM_DRD_CMD_CACHE_SRAM_USR_RD_CMD_BITLEN_Pos, esp.SPI_SRAM_DRD_CMD_CACHE_SRAM_USR_RD_CMD_BITLEN_Pos)
	spi.SRAM_DRD_CMD.ReplaceBits(psramReadQuad, esp.SPI_SRAM_DRD_CMD_CACHE_SRAM_USR_RD_CMD_VALUE_Msk>>esp.SPI_SRAM_DRD_CMD_CACHE_SRAM_USR_RD_CMD_VALUE_Pos, esp.SPI_SRAM_DRD_CMD_CACHE_SRAM_USR_RD_CMD_VALUE_Pos)
	spi.SRAM_DWR_CMD.ReplaceBits(7, esp.SPI_SRAM_DWR_CMD_CACHE_SRAM_USR_WR_CMD_BITLEN_Msk>>esp.SPI_SRAM_DWR_CMD_CACHE_SRAM_USR_WR_CMD_BITLEN_Pos, esp.SPI_SRAM_DWR_CMD_CACHE_SRAM_USR_WR_CMD_BITLEN_Pos)
	spi.SRAM_DWR_CMD.ReplaceBits(psramWriteQuad, esp.SPI_SRAM_DWR_CMD_CACHE_SRAM_USR_WR_CMD_VALUE_Msk>>esp.SPI_SRAM_DWR_CMD_CACHE_SRAM_USR_WR_CMD_VALUE_Pos, esp.SPI_SRAM_DWR_CMD_CACHE_SRAM_USR_WR_CMD_VALUE_Pos)
	spi.CACHE_SCTRL.ReplaceBits(psramReadWait+matrixWait, esp.SPI_CACHE_SCTRL_SRAM_DUMMY_CYCLELEN_Msk>>esp.SPI_CACHE_SCTRL_SRAM_DUMMY_CYCLELEN_Pos, esp.SPI_CACHE_SCTRL_SRAM_DUMMY_CYCLELEN_Pos)

	// Normal mode with 32KB pages. ESP32 TRM v5.8 table 4.3-14.
	esp.DPORT.PRO_CACHE_CTRL.ClearBits(esp.DPORT_PRO_CACHE_CTRL_PRO_DRAM_HL)
	esp.DPORT.PRO_CACHE_CTRL.ClearBits(esp.DPORT_PRO_CACHE_CTRL_PRO_DRAM_SPLIT)
	esp.DPORT.PRO_CACHE_CTRL1.ClearBits(esp.DPORT_PRO_CACHE_CTRL1_PRO_CACHE_MASK_DRAM1)
	esp.DPORT.PRO_CACHE_CTRL1.ClearBits(esp.DPORT_PRO_CACHE_CTRL1_PRO_CACHE_MASK_OPSDRAM)
	esp.DPORT.PRO_CACHE_CTRL1.ClearBits(esp.DPORT_PRO_CACHE_CTRL1_PRO_CMMU_SRAM_PAGE_MODE_Msk)
	spi.PIN.ClearBits(esp.SPI_PIN_CS1_DIS) // the cache may now select the PSRAM
}

// psramCmd is one transfer on SPI1. A phase with 0 bits is left out.
type psramCmd struct {
	cmd, cmdBits   uint32
	addr, addrBits uint32
	tx, txBits     uint32
	waitBits       uint32
	rxBits         uint32
	quad           bool
}

// psramCommand sends one transfer to the PSRAM with SPI1 and returns the first
// 64 bits that came back. See ESP-IDF psram_cmd_config and psram_cmd_recv_start.
//
//go:section .iram.psram
func psramCommand(c *psramCmd) (uint32, uint32) {
	spi := esp.SPI1
	for spi.CMD.HasBits(esp.SPI_CMD_USR) {
	}
	user, user1, user2, ctrl := spi.USER.Get(), spi.USER1.Get(), spi.USER2.Get(), spi.CTRL.Get()

	spi.USER.ReplaceBits(onIf(c.cmdBits), esp.SPI_USER_USR_COMMAND_Msk>>esp.SPI_USER_USR_COMMAND_Pos, esp.SPI_USER_USR_COMMAND_Pos)
	spi.USER2.ReplaceBits(minusOne(c.cmdBits), esp.SPI_USER2_USR_COMMAND_BITLEN_Msk>>esp.SPI_USER2_USR_COMMAND_BITLEN_Pos, esp.SPI_USER2_USR_COMMAND_BITLEN_Pos)
	spi.USER2.ReplaceBits(c.cmd, esp.SPI_USER2_USR_COMMAND_VALUE_Msk>>esp.SPI_USER2_USR_COMMAND_VALUE_Pos, esp.SPI_USER2_USR_COMMAND_VALUE_Pos)
	spi.USER.ReplaceBits(onIf(c.addrBits), esp.SPI_USER_USR_ADDR_Msk>>esp.SPI_USER_USR_ADDR_Pos, esp.SPI_USER_USR_ADDR_Pos)
	spi.USER1.ReplaceBits(minusOne(c.addrBits), esp.SPI_USER1_USR_ADDR_BITLEN_Msk>>esp.SPI_USER1_USR_ADDR_BITLEN_Pos, esp.SPI_USER1_USR_ADDR_BITLEN_Pos)
	spi.ADDR.Set(c.addr)
	spi.USER.ReplaceBits(onIf(c.txBits), esp.SPI_USER_USR_MOSI_Msk>>esp.SPI_USER_USR_MOSI_Pos, esp.SPI_USER_USR_MOSI_Pos)
	spi.MOSI_DLEN.ReplaceBits(minusOne(c.txBits), esp.SPI_MOSI_DLEN_USR_MOSI_DBITLEN_Msk>>esp.SPI_MOSI_DLEN_USR_MOSI_DBITLEN_Pos, esp.SPI_MOSI_DLEN_USR_MOSI_DBITLEN_Pos)
	spi.W[0].Set(c.tx)
	spi.USER.ReplaceBits(onIf(c.rxBits), esp.SPI_USER_USR_MISO_Msk>>esp.SPI_USER_USR_MISO_Pos, esp.SPI_USER_USR_MISO_Pos)
	spi.MISO_DLEN.ReplaceBits(minusOne(c.rxBits), esp.SPI_MISO_DLEN_USR_MISO_DBITLEN_Msk>>esp.SPI_MISO_DLEN_USR_MISO_DBITLEN_Pos, esp.SPI_MISO_DLEN_USR_MISO_DBITLEN_Pos)
	spi.USER.ReplaceBits(onIf(c.waitBits), esp.SPI_USER_USR_DUMMY_Msk>>esp.SPI_USER_USR_DUMMY_Pos, esp.SPI_USER_USR_DUMMY_Pos)
	spi.USER1.ReplaceBits(minusOne(c.waitBits), esp.SPI_USER1_USR_DUMMY_CYCLELEN_Msk>>esp.SPI_USER1_USR_DUMMY_CYCLELEN_Pos, esp.SPI_USER1_USR_DUMMY_CYCLELEN_Pos)

	quad := uint32(0)
	if c.quad {
		quad = 1
	}
	spi.USER.ReplaceBits(quad, esp.SPI_USER_FWRITE_QIO_Msk>>esp.SPI_USER_FWRITE_QIO_Pos, esp.SPI_USER_FWRITE_QIO_Pos)
	spi.USER.ClearBits(esp.SPI_USER_FWRITE_DIO)
	spi.USER.ClearBits(esp.SPI_USER_FWRITE_QUAD)
	spi.USER.ClearBits(esp.SPI_USER_FWRITE_DUAL)
	spi.CTRL.ReplaceBits(quad, esp.SPI_CTRL_FREAD_QIO_Msk>>esp.SPI_CTRL_FREAD_QIO_Pos, esp.SPI_CTRL_FREAD_QIO_Pos)
	spi.CTRL.ClearBits(esp.SPI_CTRL_FREAD_QUAD)
	spi.CTRL.ClearBits(esp.SPI_CTRL_FREAD_DUAL)
	spi.CTRL.ClearBits(esp.SPI_CTRL_FREAD_DIO)

	// Select line 1 (PSRAM) instead of line 0 (flash).
	spi.PIN.ClearBits(esp.SPI_PIN_CS1_DIS)
	spi.PIN.SetBits(esp.SPI_PIN_CS0_DIS)
	for esp.SPI0.EXT2.Get() != 0 { // the cache shares the wires, so wait until it is idle
	}
	esp.DPORT.HOST_INF_SEL.SetBits(1 << 14) // not in the TRM, as ESP-IDF
	spi.CMD.SetBits(esp.SPI_CMD_USR)
	for spi.CMD.HasBits(esp.SPI_CMD_USR) {
	}
	esp.DPORT.HOST_INF_SEL.ClearBits(1 << 14)
	spi.PIN.SetBits(esp.SPI_PIN_CS1_DIS)
	spi.PIN.ClearBits(esp.SPI_PIN_CS0_DIS)

	w0, w1 := spi.W[0].Get(), spi.W[1].Get()
	spi.USER.Set(user)
	spi.USER1.Set(user1)
	spi.USER2.Set(user2)
	spi.CTRL.Set(ctrl)
	return w0, w1
}

//go:section .iram.psram
func onIf(bits uint32) uint32 {
	if bits != 0 {
		return 1
	}
	return 0
}

//go:section .iram.psram
func minusOne(bits uint32) uint32 {
	if bits == 0 {
		return 0
	}
	return bits - 1
}

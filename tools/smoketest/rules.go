package main

// Each example names the build tags a target must provide to build it. The
// tool builds each example on one target per parent target.
var (
	deepsleep  = example("examples/deepsleep", "machine.deepsleep")
	echo       = example("examples/echo", "machine.uart")
	flash      = example("examples/flash", "machine.flash")
	i2cScan    = example("examples/i2c-scan", "machine.i2c")
	i2sTone    = example("examples/i2s-tone", "machine.i2s")
	mcp3008    = example("examples/mcp3008", "machine.spi")
	psram      = example("examples/psram", "machine.psram")
	rand       = example("examples/rand", "machine.hwrng")
	rmt        = example("examples/rmt", "machine.rmt")
	usbStorage = example("examples/usb-storage", "machine.usb")
	watchdog   = example("examples/watchdog", "machine.watchdog")
)

// Targets that rules name.
var (
	atsamd21e18a = target("atsamd21e18a")
	atsamd21g18a = target("atsamd21g18a")
	esp32        = target("esp32")
	esp32p4      = target("esp32p4")
	fe310        = target("fe310")
	nrf52        = target("nrf52")
	nrf52833     = target("nrf52833")
	nrf52840     = target("nrf52840")
	riscvQEMU    = target("riscv-qemu")
	stm32        = target("stm32")
	stm32f7      = target("stm32f7")
	stm32wlx     = target("stm32wlx")
)

// rules lists the known exceptions.
func rules(r *ruleSet) {
	r.noExample("machine.spi_tx", "selects the SPI Tx implementation that examples/mcp3008 builds")

	// Known failures
	r.skip(deepsleep, nrf52, "the example defines no wakePin for pca10040")
	r.skip(deepsleep, nrf52833, "the example defines no wakePin for microbit-v2")
	r.skip(deepsleep, nrf52840, "the example defines wakePin only for xiao-ble")
	r.skip(flash, stm32f7, "machine_stm32_flash.go does not build for stm32f7")
	r.skip(i2cScan, stm32, "stm32u031 defines no I2C0")
	r.skip(mcp3008, esp32, "machine_esp32.go defines SPI2 and SPI3 but no SPI0")
	r.skip(mcp3008, esp32p4, "machine_esp32p4_spi.go defines SPI2 but no SPI0")
	r.skip(mcp3008, fe310, "board_hifive1b_baremetal.go defines SPI1 but no SPI0")
	r.skip(mcp3008, stm32wlx, "board_gnse.go defines SPI3 but no SPI0")
	r.skip(rand, riscvQEMU, "a .hex output fails with non-contiguous ROM segments")
	r.skip(usbStorage, atsamd21e18a, "the example overflows the 32 KB RAM")
	r.skip(usbStorage, atsamd21g18a, "the example overflows the 32 KB RAM")
	r.skip(rmt, esp32, "adafruit-esp32-feather-v2 defines no machine.D0")
	r.skip(rmt, target("esp32c3"), "esp-c3-32s-kit defines no machine.D0")
	r.skip(rmt, target("esp32c5"), "esp32c5-devkitc-1 defines no machine.D0")
	r.skip(rmt, target("esp32s3"), "esp32s3-box-3 defines no machine.D0")
}

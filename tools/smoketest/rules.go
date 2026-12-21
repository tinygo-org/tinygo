package main

// Each example names the build tags a target must provide to build it. The
// tool builds each example on one target per parent target.
var (
	adc        = example("examples/adc", "machine.adc")
	blinky1    = example("examples/blinky1", "machine.gpio")
	deepsleep  = example("examples/deepsleep", "machine.deepsleep")
	echo       = example("examples/echo", "machine.uart")
	flash      = example("examples/flash", "machine.flash")
	hwrng      = example("examples/hwrng", "machine.hwrng")
	i2cScan    = example("examples/i2c-scan", "machine.i2c")
	i2sTone    = example("examples/i2s-tone", "machine.i2s")
	mcp3008    = example("examples/mcp3008", "machine.spi")
	pwm        = example("examples/pwm", "machine.pwm")
	psram      = example("examples/psram", "machine.psram")
	rand       = example("examples/rand", "machine.hwrng")
	rmt        = example("examples/rmt", "machine.rmt")
	usbStorage = example("examples/usb-storage", "machine.usb")
	watchdog   = example("examples/watchdog", "machine.watchdog")
)

// Targets that rules name.
var (
	atsamd51g19a = target("atsamd51g19a")
	atsamd51j19a = target("atsamd51j19a")
	attiny85     = target("attiny85")
	stm32h7      = target("stm32h7")
	teensy40     = target("teensy40")
	teensy41     = target("teensy41")
	atsamd51j20a = target("atsamd51j20a")
	atsamd51p19a = target("atsamd51p19a")
	atsamd51p20a = target("atsamd51p20a")
	atsame51j19a = target("atsame51j19a")
	atsame54p20a = target("atsame54p20a")
	esp32c3      = target("esp32c3")
	esp32s3      = target("esp32s3")
	rp2350       = target("rp2350")
	stm32f4      = target("stm32f4")
	stm32g0      = target("stm32g0")
	teensy36     = target("teensy36")
	atmega1284p  = target("atmega1284p")
	atmega328pb  = target("atmega328pb")
	attiny1616   = target("attiny1616")
	esp32c5      = target("esp32c5")
	esp32c6      = target("esp32c6")
	esp32h2      = target("esp32h2")
	nrf51        = target("nrf51")
	rp2040       = target("rp2040")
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

// py32PartNumbers holds the py32 parent targets of part-number targets.
var py32PartNumbers = []*targetRef{
	target("py32e407xx"),
	target("py32f001cxx"),
	target("py32f002axx"),
	target("py32f002cxx"),
	target("py32f002xxx"),
	target("py32f002zxx"),
	target("py32f003xx"),
	target("py32f021xx"),
	target("py32f031xx"),
	target("py32f032xx"),
	target("py32f040cxx"),
	target("py32f040epxx"),
	target("py32f040exx"),
	target("py32f040xx"),
	target("py32f071cxx"),
	target("py32f071exx"),
	target("py32f071xx"),
	target("py32f072cxx"),
	target("py32f072exx"),
	target("py32f072xx"),
	target("py32f403xx"),
	target("py32f410xx"),
	target("py32l020xx"),
	target("py32l090xx"),
	target("py32m010xx"),
	target("py32m020xx"),
	target("py32m030xx"),
	target("py32m031xx"),
	target("py32m070cxx"),
	target("py32m070xx"),
	target("py32md310xx"),
	target("py32md320xx"),
	target("py32md410xx"),
	target("py32md420xx"),
	target("py32md430xx"),
	target("py32t020xx"),
	target("py32t090xx"),
	target("py32t092xx"),
}

// rules lists the known exceptions.
func rules(r *ruleSet) {
	r.noExample("machine.spi_tx", "selects the SPI Tx implementation that examples/mcp3008 builds")

	// Known failures
	r.skip(adc, atmega1284p, "atmega1284p defines no machine.ADC2")
	r.skip(adc, atmega328pb, "atmega328pb defines no machine.ADC2")
	r.skip(adc, atsamd21e18a, "gemma-m0 defines no machine.ADC2")
	r.skip(adc, atsamd51g19a, "itsybitsy-m4 defines no machine.ADC2")
	r.skip(adc, atsamd51j19a, "feather-m4 defines no machine.ADC2")
	r.skip(adc, atsamd51j20a, "pyportal defines no machine.ADC2")
	r.skip(adc, atsamd51p20a, "grandcentral-m4 defines no machine.ADC2")
	r.skip(adc, atsame51j19a, "feather-m4-can defines no machine.ADC2")
	r.skip(adc, atsame54p20a, "atsame54-xpro defines no machine.ADC2")
	r.skip(adc, attiny85, "digispark defines no machine.ADC2")
	r.skip(adc, esp32, "adafruit-esp32-feather-v2 defines no machine.ADC2")
	r.skip(adc, nrf52840, "bluemicro840 defines no machine.ADC2")
	r.skip(adc, stm32f4, "feather-stm32f405 defines no machine.ADC2")
	r.skip(adc, stm32g0, "amken-trio defines no machine.ADC2")
	r.skip(adc, stm32h7, "nucleo-h753zi defines no machine.ADC2")
	r.skip(adc, teensy40, "teensy40 defines no machine.ADC2")
	r.skip(adc, teensy41, "teensy41 defines no machine.ADC2")
	r.skip(pwm, atmega328pb, "examples/pwm has no file for atmega328pb")
	r.skip(pwm, atsamd21e18a, "examples/pwm has no file for gemma-m0")
	r.skip(pwm, atsamd21g18a, "examples/pwm has no file for arduino-m0")
	r.skip(pwm, atsamd51j20a, "examples/pwm has no file for pyportal")
	r.skip(pwm, atsamd51p19a, "examples/pwm has no file for wioterminal")
	r.skip(pwm, atsamd51p20a, "examples/pwm has no file for grandcentral-m4")
	r.skip(pwm, atsame51j19a, "examples/pwm has no file for feather-m4-can")
	r.skip(pwm, atsame54p20a, "examples/pwm has no file for atsame54-xpro")
	r.skip(pwm, esp32, "examples/pwm has no file for adafruit-esp32-feather-v2")
	r.skip(pwm, esp32c3, "examples/pwm has no file for esp-c3-32s-kit")
	r.skip(pwm, esp32c5, "examples/pwm has no file for esp32c5-devkitc-1")
	r.skip(pwm, esp32s3, "examples/pwm has no file for esp32s3-box-3")
	r.skip(pwm, nrf52, "examples/pwm has no file for pca10040")
	r.skip(pwm, nrf52833, "examples/pwm has no file for microbit-v2")
	r.skip(pwm, nrf52840, "examples/pwm has no file for bluemicro840")
	r.skip(pwm, rp2040, "examples/pwm has no file for ae-rp2040")
	r.skip(pwm, rp2350, "examples/pwm has no file for badger2350")
	r.skip(pwm, stm32, "examples/pwm has no file for stm32u031")
	r.skip(pwm, stm32f4, "examples/pwm has no file for feather-stm32f405")
	r.skip(pwm, stm32g0, "examples/pwm has no file for amken-trio")
	r.skip(pwm, stm32wlx, "examples/pwm has no file for gnse")
	r.skip(pwm, teensy36, "examples/pwm has no file for teensy36")
	r.skip(blinky1, atmega1284p, "atmega1284p defines no machine.LED")
	r.skip(blinky1, atmega328pb, "board_atmega328pb.go defines no LED")
	r.skip(blinky1, attiny1616, "attiny1616 defines no machine.LED")
	r.skip(blinky1, esp32c5, "board_esp32c5-devkitc-1.go defines no LED")
	r.skip(blinky1, esp32c6, "board_waveshare-esp32c6-lcd-1.47.go defines no LED")
	r.skip(blinky1, esp32h2, "board_esp32h2-devkitm-1.go defines no LED")
	r.skip(blinky1, nrf51, "board_hw-651.go defines no LED")
	r.skip(blinky1, nrf52833, "board_microbit-v2.go defines no LED")
	r.skip(blinky1, rp2040, "board_ae_rp2040.go defines no LED")
	r.skip(blinky1, stm32, "stm32u031 defines no machine.LED")
	for _, t := range py32PartNumbers {
		r.skip(blinky1, t, "py32 part-number targets define no machine.LED")
	}
	r.skip(deepsleep, nrf52, "the example defines no wakePin for pca10040")
	r.skip(deepsleep, nrf52833, "the example defines no wakePin for microbit-v2")
	r.skip(deepsleep, nrf52840, "the example defines wakePin only for xiao-ble")
	r.skip(flash, stm32f7, "machine_stm32_flash.go does not build for stm32f7")
	r.skip(i2cScan, stm32, "stm32u031 defines no I2C0")
	r.skip(mcp3008, esp32, "machine_esp32.go defines SPI2 and SPI3 but no SPI0")
	r.skip(mcp3008, esp32p4, "machine_esp32p4_spi.go defines SPI2 but no SPI0")
	r.skip(mcp3008, fe310, "board_hifive1b_baremetal.go defines SPI1 but no SPI0")
	r.skip(mcp3008, stm32wlx, "board_gnse.go defines SPI3 but no SPI0")
	r.skip(hwrng, riscvQEMU, "a .hex output fails with non-contiguous ROM segments")
	r.skip(rand, riscvQEMU, "a .hex output fails with non-contiguous ROM segments")
	r.skip(usbStorage, atsamd21e18a, "the example overflows the 32 KB RAM")
	r.skip(usbStorage, atsamd21g18a, "the example overflows the 32 KB RAM")
	r.skip(rmt, esp32, "adafruit-esp32-feather-v2 defines no machine.D0")
	r.skip(rmt, target("esp32c3"), "esp-c3-32s-kit defines no machine.D0")
	r.skip(rmt, target("esp32c5"), "esp32c5-devkitc-1 defines no machine.D0")
	r.skip(rmt, target("esp32s3"), "esp32s3-box-3 defines no machine.D0")
}

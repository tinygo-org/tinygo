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

// Examples that only explicit builds select.
var (
	blinky2          = example("examples/blinky2")
	button           = example("examples/button")
	button2          = example("examples/button2")
	can              = example("examples/can")
	caninterrupt     = example("examples/caninterrupt")
	dac              = example("examples/dac")
	deviceID         = example("examples/device-id")
	echo2            = example("examples/echo2")
	embed            = example("examples/embed")
	empty            = example("examples/empty")
	helloWasmUnknown = example("examples/hello-wasm-unknown")
	hidKeyboard      = example("examples/hid-keyboard")
	hidMouse         = example("examples/hid-mouse")
	i2cTarget        = example("examples/i2c-target")
	i2s              = example("examples/i2s")
	machinetest      = example("examples/machinetest")
	memstats         = example("examples/memstats")
	microbitBlink    = example("examples/microbit-blink")
	pininterrupt     = example("examples/pininterrupt")
	pwmInterrupt     = example("examples/pwm-interrupt")
	repl             = example("examples/repl")
	reset            = example("examples/reset")
	rtcinterrupt     = example("examples/rtcinterrupt")
	serial           = example("examples/serial")
	systick          = example("examples/systick")
	temp             = example("examples/temp")
	test             = example("examples/test")
	timeOffset       = example("examples/time-offset")
	touch            = example("examples/touch")
	uart             = example("examples/uart")
	usbMidi          = example("examples/usb-midi")
	wasmExport       = example("examples/wasm/export")
	wasmMain         = example("examples/wasm/main")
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

	// Parent targets that use the drivers of another parent target.
	r.fold(atsamd51g19a, atsamd51j19a, "same atsamd51 drivers as atsamd51j19a")
	r.fold(atsamd51j20a, atsamd51j19a, "same atsamd51 drivers as atsamd51j19a")
	r.fold(atsamd51p19a, atsamd51j19a, "same atsamd51 drivers as atsamd51j19a")
	r.fold(atsamd51p20a, atsamd51j19a, "same atsamd51 drivers as atsamd51j19a")
	r.fold(atsame51j19a, atsame54p20a, "same atsame5x drivers as atsame54p20a")
	r.fold(atsamd21e18a, atsamd21g18a, "same atsamd21 drivers as atsamd21g18a")
	r.fold(target("stm32l0x2"), target("stm32l0"), "same stm32l0 drivers as stm32l0")
	r.fold(target("atmega2560"), target("atmega1280"), "same atmega drivers as atmega1280")
	r.fold(atmega328pb, target("atmega328p"), "same atmega drivers as atmega328p")

	// py32 parent targets that compile the same machine and runtime files.
	r.fold(target("py32f021xx"), target("py32f002axx"), "same machine and runtime files as py32f002axx")
	r.fold(target("py32f031xx"), target("py32f002axx"), "same machine and runtime files as py32f002axx")
	r.fold(target("py32m020xx"), target("py32f002axx"), "same machine and runtime files as py32f002axx")
	r.fold(target("py32m030xx"), target("py32f002axx"), "same machine and runtime files as py32f002axx")
	r.fold(target("py32m031xx"), target("py32f002axx"), "same machine and runtime files as py32f002axx")
	r.fold(target("py32md310xx"), target("py32f002axx"), "same machine and runtime files as py32f002axx")
	r.fold(target("py32md320xx"), target("py32f002axx"), "same machine and runtime files as py32f002axx")
	r.fold(target("py32md410xx"), target("py32f002axx"), "same machine and runtime files as py32f002axx")
	r.fold(target("py32md420xx"), target("py32f002axx"), "same machine and runtime files as py32f002axx")
	r.fold(target("py32md430xx"), target("py32f002axx"), "same machine and runtime files as py32f002axx")
	r.fold(target("py32f002zxx"), target("py32f002xxx"), "same machine and runtime files as py32f002xxx")
	r.fold(target("py32l020xx"), target("py32f002xxx"), "same machine and runtime files as py32f002xxx")
	r.fold(target("py32m010xx"), target("py32f002xxx"), "same machine and runtime files as py32f002xxx")
	r.fold(target("py32f040epxx"), target("py32f040cxx"), "same machine and runtime files as py32f040cxx")
	r.fold(target("py32f040exx"), target("py32f040cxx"), "same machine and runtime files as py32f040cxx")
	r.fold(target("py32f071cxx"), target("py32f040cxx"), "same machine and runtime files as py32f040cxx")
	r.fold(target("py32f071exx"), target("py32f040cxx"), "same machine and runtime files as py32f040cxx")
	r.fold(target("py32f071xx"), target("py32f040cxx"), "same machine and runtime files as py32f040cxx")
	r.fold(target("py32f072cxx"), target("py32f040cxx"), "same machine and runtime files as py32f040cxx")
	r.fold(target("py32f072exx"), target("py32f040cxx"), "same machine and runtime files as py32f040cxx")
	r.fold(target("py32f072xx"), target("py32f040cxx"), "same machine and runtime files as py32f040cxx")
	r.fold(target("py32m070cxx"), target("py32f040cxx"), "same machine and runtime files as py32f040cxx")
	r.fold(target("py32m070xx"), target("py32f040cxx"), "same machine and runtime files as py32f040cxx")
	r.fold(target("py32t090xx"), target("py32l090xx"), "same machine and runtime files as py32l090xx")
	r.fold(target("py32t092xx"), target("py32l090xx"), "same machine and runtime files as py32l090xx")

	// Explicit builds of examples that no tag selects on these targets.
	r.build(adc, target("esp32-coreboard-v2"))
	r.build(blinky1,
		target("pico2-ice"),
		target("pca10040-s132v6"),
		target("pca10031"),
		target("feather-m0"),
		target("trinket-m0"),
		target("circuitplay-bluefruit"),
		target("clue-alpha"),
		target("matrixportal-m4"),
		target("pybadge"),
		target("metro-m4-airlift"),
		target("particle-argon"),
		target("particle-boron"),
		target("particle-xenon"),
		target("pinetime"),
		target("x9pro"),
		target("pca10059-s140v7"),
		target("reelboard-s140v7"),
		target("pygamer"),
		target("xiao"),
		target("xiao-ble-plus"),
		target("rak4631"),
		target("feather-nrf52840-sense"),
		target("itsybitsy-nrf52840"),
		target("p1am-100"),
		target("arduino-nano33"),
		target("arduino-mkrwifi1010"),
		target("pico"),
		target("pico-w"),
		target("nano-33-ble"),
		target("nano-rp2040"),
		target("feather-rp2040"),
		target("macropad-rp2040"),
		target("badger2040"),
		target("badger2040-w"),
		target("tufty2040"),
		target("thingplus-rp2040"),
		target("xiao-rp2040"),
		target("challenger-rp2040"),
		target("gopher-badge"),
		target("gopher-arcade"),
		target("tiny2350"),
		target("blinky2350"),
		target("rp2350b-mini-a"),
		target("tufty2350"),
		target("waveshare-rp2350-pizero"),
		target("metro-rp2350"),
		target("xiao-rp2350"),
		target("nucleo-f103rb"),
		target("nucleo-l476rg"),
		target("nucleo-wl55jc"),
		target("stm32f469disco"),
		target("lorae5"),
		target("swan"),
		target("mksnanov3"),
		target("nucleo-g0b1re"),
		target("arduino-nano"),
		target("esp32-mini32"),
		target("nodemcu"),
		target("xiao-esp32c5"),
		target("xiao-esp32c6"),
		target("feather-esp32s3-tft"),
		target("esp32-c3-devkit-rust-1"),
		target("esp32c3-12f"),
		target("elecrow-rp2040"),
		target("elecrow-rp2350"),
	)
	r.build(blinky2,
		target("pca10040"),
		target("reelboard"),
		target("pca10056"),
		target("pca10059"),
		target("bluemicro840"),
		target("stm32f4disco"),
	)
	r.build(button, target("pca10040"))
	r.build(button2, target("pca10040"))
	r.build(can, target("atsame54-xpro"))
	r.build(caninterrupt, target("feather-m4-can"))
	r.build(dac,
		target("circuitplay-express"),
		target("pyportal"),
	)
	r.build(deviceID, target("feather-rp2040"))
	r.build(echo,
		target("pga2350"),
		target("microbit-s110v8"),
		target("qtpy-rp2040"),
		target("kb2040"),
		target("waveshare-rp2040-zero"),
		target("waveshare-rp2040-pizero"),
		target("thumby"),
		target("waveshare-rp2040-tiny"),
		target("vicharak_shrike-lite"),
		target("py32t020x5"),
		target("py32f002xx5"),
		target("py32f031x8"),
		target("py32f040exb"),
		target("py32f040xb"),
		target("py32f071cxb"),
		target("py32f071exb"),
		target("py32f071xb"),
		target("py32f072cxb"),
		target("py32f072exb"),
		target("py32f072xb"),
	)
	r.build(echo2, target("pca10040"))
	r.build(embed,
		target("nrf52840-mdk"),
		target("feather-m4"),
		target("pico2"),
		target("arduino"),
		target("esp32p4-module-devkit"),
	)
	r.build(empty,
		target("stm32u031"),
		target("attiny1616"),
	)
	r.build(helloWasmUnknown, target("wasm-unknown"))
	r.build(hidKeyboard,
		target("wioterminal"),
		target("feather-nrf52840"),
		target("circuitplay-express"),
	)
	r.build(hidMouse, target("wioterminal"))
	r.build(i2cTarget, target("feather-rp2040"))
	r.build(i2s, target("circuitplay-express"))
	r.build(machinetest,
		target("pca10040"),
		target("qtpy"),
		target("nrf52840-s140v6-uf2-generic"),
		target("atmega1284p"),
		target("esp32-generic"),
		target("esp32c3-generic"),
		target("esp32s3-generic"),
		target("esp32c5-devkitc-1"),
		target("xiao-esp32c5"),
		target("waveshare-esp32c6-lcd-1.47"),
		target("esp32h2-devkitm-1"),
		target("qtpy-esp32c3"),
		target("m5stamp-c3"),
		target("xiao-esp32c3"),
		target("makerfabs-esp32c3spi35"),
		target("hw-651"),
		target("hw-651-s110v8"),
		target("m5stack-core2"),
		target("m5stack"),
		target("m5stamp-s3a"),
		target("m5stamp-fly"),
		target("m5stick-c"),
		target("m5paper"),
		target("mch2022"),
	)
	r.build(mcp3008, target("arduino-zero"))
	r.build(memstats, target("pca10040"))
	r.build(microbitBlink,
		target("microbit"),
		target("microbit-v2"),
		target("microbit-v2-s113v7"),
		target("microbit-v2-s140v7"),
	)
	r.build(pininterrupt, target("pca10040"))
	r.build(pwm,
		target("arduino-uno-r4-minima"),
		target("arduino-uno-r4-wifi"),
		target("itsybitsy-m0"),
		target("stm32f4disco-1"),
		target("nucleo-f401re"),
		target("esp32-coreboard-v2"),
		target("xiao-esp32c5"),
		target("xiao-esp32s3"),
		target("esp32c3-supermini"),
	)
	r.build(pwmInterrupt, target("pico"))
	r.build(repl,
		target("teensy36"),
		target("teensy32"),
		target("tessel1"),
		target("pico2-w"),
		target("arduino-uno"),
		target("esp32s3-generic"),
	)
	r.build(reset,
		target("pico2"),
		target("pca10056"),
		target("itsybitsy-m4"),
		target("nucleo-l432kc"),
		target("nucleo-h753zi"),
		target("esp32-coreboard-v2"),
		target("esp32c3-generic"),
		target("esp32s3-generic"),
		target("xiao-esp32c6"),
	)
	r.build(rmt,
		target("xiao-esp32c3"),
		target("xiao-esp32s3"),
		target("xiao-esp32c5"),
		target("esp32-coreboard-v2"),
	)
	r.build(rtcinterrupt, target("nano-rp2040"))
	r.build(serial,
		target("stm32l0x1"),
		target("arduino-uno-q"),
		target("microview"),
		target("esp32c5-devkitc-1"),
		target("esp32h2-devkitm-1"),
		target("esp32p4-module-devkit"),
	)
	r.build(systick, target("pca10040"))
	r.build(temp, target("trinkey-qt2040"))
	r.build(test, target("pca10040"))
	r.build(timeOffset, target("pca10040"))
	r.build(touch,
		target("esp32-coreboard-v2"),
		target("esp32s3-supermini"),
	)
	r.build(uart, target("btt-skr-pico"))
	r.build(usbMidi, target("feather-nrf52840"))
	r.build(wasmExport, target("wasm"))
	r.build(wasmMain, target("wasm"))
}

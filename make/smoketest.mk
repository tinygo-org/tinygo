# Smoke tests: check that TinyGo can build a binary for every supported board.

.PHONY: testchdir
testchdir:
	# test 'build' command with{,out} -C argument
	$(TINYGO) build -C tests/testing/chdir chdir.go && rm tests/testing/chdir/chdir
	$(TINYGO) build ./tests/testing/chdir/chdir.go && rm chdir
	# test 'run' command with{,out} -C argument
	EXPECT_DIR=$(PWD)/tests/testing/chdir $(TINYGO) run -C tests/testing/chdir chdir.go
	EXPECT_DIR=$(PWD) $(TINYGO) run ./tests/testing/chdir/chdir.go

SMOKETEST_SUBTARGETS = \
	smoketest-selftest \
	smoketest-examples \
	smoketest-wasm-sim \
	smoketest-samd \
	smoketest-rp2xxx \
	smoketest-py32 \
	smoketest-avr \
	smoketest-esp \
	smoketest-bcm \
	smoketest-wasm \
	smoketest-flags \
	smoketest-target

.PHONY: smoketest $(SMOKETEST_SUBTARGETS)

# Build a binary for every supported board. Run `make -j smoketest` to
# build the groups in parallel.
smoketest: testchdir $(SMOKETEST_SUBTARGETS)

# Each group writes to its own output name so that a parallel build does
# not let one group overwrite the output of another.
SMOKE_OUT = build/smoke/test

build/smoke:
	@mkdir -p build/smoke

# Build the examples in tools/smoketest/rules.go. CI passes -shard=i/n in
# SMOKETEST_TARGET_FLAGS.
smoketest-target:
	$(GO) run ./tools/smoketest -o build/smoke/target $(SMOKETEST_TARGET_FLAGS) $(TINYGO)

smoketest-selftest: | build/smoke
	$(TINYGO) version
	$(TINYGO) targets > /dev/null
	# regression test for #2892
	cd tests/testing/recurse && ($(TINYGO) test ./... > recurse.log && cat recurse.log && test $$(wc -l < recurse.log) = 2 && rm recurse.log)
	# compile-only platform-independent examples
	cd tests/text/template/smoke && $(TINYGO) test -c && rm -f smoke.test
	# regression test for #2563
	cd tests/os/smoke && $(TINYGO) test -c -target=pybadge && rm smoke.test

smoketest-examples: SMOKE_OUT = build/smoke/examples
smoketest-examples: | build/smoke
	$(TINYGO) build             -o $(SMOKE_OUT).efi -target=uefi-amd64          examples/repl
	@$(MD5SUM) $(SMOKE_OUT).efi

smoketest-wasm-sim: SMOKE_OUT = build/smoke/wasm-sim
smoketest-wasm-sim: | build/smoke
	# test simulated boards on play.tinygo.org
ifneq ($(WASM), 0)
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=arduino_uno          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=hifive1b             examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=reelboard            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=microbit             examples/microbit-blink
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=circuitplay_express  examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=circuitplay_bluefruit examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=mch2022              examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=gopher_badge         examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=pico                 examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=xiao_esp32s3         examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=m5stamp_fly          examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).wasm
	GOOS=js GOARCH=wasm $(TINYGO) build -size short -o $(SMOKE_OUT).wasm -tags=esp32c3_supermini    examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).wasm
endif

smoketest-samd: SMOKE_OUT = build/smoke/samd
smoketest-samd: | build/smoke
	$(TINYGO) build -size short -o $(SMOKE_OUT).gba -target=gameboy-advance     examples/gba-display
	@$(MD5SUM) $(SMOKE_OUT).gba

smoketest-rp2xxx: SMOKE_OUT = build/smoke/rp2xxx
smoketest-rp2xxx: | build/smoke
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico -gc=leaking    examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico -scheduler=cores examples/core-assign
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico -scheduler=cores examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico -scheduler=cores examples/flash
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2 -scheduler=cores examples/core-assign
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2 -scheduler=cores examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2 -scheduler=cores examples/flash
	@$(MD5SUM) $(SMOKE_OUT).hex

smoketest-py32: SMOKE_OUT = build/smoke/py32
smoketest-py32: | build/smoke
ifneq ($(PY32), 0)
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f002bx5         ./testdata/py32-uart
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f003x6         ./testdata/py32-uart
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f030x8         ./testdata/py32-uart
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f030x8         ./testdata/py32-clock
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f001cx4        ./testdata/py32-clock
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f002bx5        ./testdata/py32-clock
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f002cx5        ./testdata/py32-clock
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f032x8         ./testdata/py32-clock
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f040cxb        ./testdata/py32-clock
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32l090xb         ./testdata/py32-clock
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f410xb         ./testdata/py32-clock
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f403xb         ./testdata/py32-clock
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32e407xc         ./testdata/py32-clock
	@$(MD5SUM) $(SMOKE_OUT).hex
endif

smoketest-avr: SMOKE_OUT = build/smoke/avr
smoketest-avr: | build/smoke
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno -scheduler=tasks  examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=digispark -gc=leaking examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex

smoketest-esp: SMOKE_OUT = build/smoke/esp
smoketest-esp: | build/smoke
ifneq ($(XTENSA), 0)
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-generic -scheduler=cores examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-generic -scheduler=cores examples/core-assign
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2 -scheduler=cores examples/flash
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).uf2 -target=xiao-ble           examples/deepsleep
	@$(MD5SUM) $(SMOKE_OUT).uf2
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic -scheduler=cores examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic -scheduler=cores examples/core-assign
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic -scheduler=cores examples/flash
	@$(MD5SUM) $(SMOKE_OUT).bin
	# esp32p4-module-devkit
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32p4-module-devkit -scheduler=cores examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32p4-module-devkit -scheduler=cores examples/core-assign
	# xiao-esp32s3
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3 -tags=usbotg examples/echo
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3 -tags=usbotg examples/usb-storage
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3 -tags=usbotg examples/hid-joystick
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3 -tags=usbotg examples/badge-usb-joystick
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3 -tags=usbotg -scheduler=cores examples/usb-storage
	@$(MD5SUM) $(SMOKE_OUT).bin
endif

smoketest-bcm: SMOKE_OUT = build/smoke/bcm
smoketest-bcm: | build/smoke
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-zero-w -serial=uart examples/repl
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-zero-w  examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-2b -serial=uart examples/repl
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-2b      examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-3b -serial=uart examples/repl
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-3b      examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-1b -serial=uart examples/repl
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-1b      examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf

smoketest-wasm: SMOKE_OUT = build/smoke/wasm
smoketest-wasm: | build/smoke
ifneq ($(WASM), 0)
	$(TINYGO) build -size short -o $(SMOKE_OUT).wasm -target=wasm-unknown -opt=2 ./testdata/wasm-unknown-opt
endif

smoketest-flags: SMOKE_OUT = build/smoke/flags
smoketest-flags: | build/smoke
	# test various compiler flags
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040 -gc=none -scheduler=none examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040 -opt=1     examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040 -serial=none examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040 -serial=rtt examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build             -o $(SMOKE_OUT).nro -target=nintendoswitch      examples/echo2
	@$(MD5SUM) $(SMOKE_OUT).nro
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040 -opt=0     ./testdata/stdlib.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            ./testdata/atomic-sub
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico                ./testdata/atomic-sub
	@$(MD5SUM) $(SMOKE_OUT).hex
	GOOS=linux GOARCH=arm $(TINYGO) build -size short -o $(SMOKE_OUT).elf       ./testdata/cgo
	GOOS=linux GOARCH=mips    $(TINYGO) build -size short -o $(SMOKE_OUT).elf   ./testdata/cgo
	GOOS=windows GOARCH=amd64 $(TINYGO) build -size short -o $(SMOKE_OUT).exe   ./testdata/cgo
	GOOS=windows GOARCH=arm64 $(TINYGO) build -size short -o $(SMOKE_OUT).exe   ./testdata/cgo
	GOOS=darwin GOARCH=amd64 $(TINYGO) build  -size short -o $(SMOKE_OUT)       ./testdata/cgo
	GOOS=darwin GOARCH=arm64 $(TINYGO) build  -size short -o $(SMOKE_OUT)       ./testdata/cgo
ifneq ($(OS),Windows_NT)
	# TODO: this does not yet work on Windows. Somehow, unused functions are
	# not garbage collected.
	$(TINYGO) build -o $(SMOKE_OUT).elf -gc=leaking -scheduler=none examples/serial
endif

# The host dependent part of the quick smoke test, plus a canary that shows cross
# compilation works from this host. Cross compilation gives the same result on
# every host, thus a second runner of the same OS only needs this part.
.PHONY: smoketest-host
smoketest-host: SMOKE_OUT = build/smoke/host
smoketest-host: testchdir | build/smoke
	$(TINYGO) version
	$(TINYGO) targets > /dev/null
	# regression test for #2892
	cd tests/testing/recurse && ($(TINYGO) test ./... > recurse.log && cat recurse.log && test $$(wc -l < recurse.log) = 2 && rm recurse.log)
ifneq ($(OS),Windows_NT)
	# TODO: this does not yet work on Windows. Somehow, unused functions are
	# not garbage collected.
	$(TINYGO) build -o $(SMOKE_OUT).elf -gc=leaking -scheduler=none examples/serial
endif
	# canary, nrf52 Cortex-M4
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
ifneq ($(WASM), 0)
	# canary, wasm
	$(TINYGO) build -size short -o $(SMOKE_OUT).wasm -target=wasm               examples/wasm/main
endif

# A representative board for each processor architecture. This answers the
# question "can TinyGo build a binary for each architecture" at a fraction of
# the cost of the full smoke test, which runs separately on Linux.
.PHONY: smoketest-quick
smoketest-quick: SMOKE_OUT = build/smoke/quick
smoketest-quick: smoketest-host | build/smoke
	# nrf51, Cortex-M0
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microbit            examples/microbit-blink
	@$(MD5SUM) $(SMOKE_OUT).hex
	# nrf52840 with SoftDevice, which uses a different memory layout
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10056-s140v7     examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# samd21, Cortex-M0+
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=circuitplay-express examples/i2s
	@$(MD5SUM) $(SMOKE_OUT).hex
	# samd51, Cortex-M4 with hardware floating point
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-m4          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# same5x, which adds CAN
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=atsame54-xpro       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# rp2040, dual Cortex-M0+ with a second stage bootloader
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico                examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# rp2350, Cortex-M33
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2               examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# i.MX RT1062, Cortex-M7
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=teensy41            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# ARM7TDMI, the only target that is not Thumb-2
	$(TINYGO) build -size short -o $(SMOKE_OUT).gba -target=gameboy-advance     examples/gba-display
	@$(MD5SUM) $(SMOKE_OUT).gba
	# AVR, ATmega328p
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno         examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# AVR, ATtiny85, which has a smaller instruction set than the ATmega
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=digispark           examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# RISC-V 32 bit, esp32c3. Not behind the XTENSA flag, so the compatibility
	# test also builds it.
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-supermini   examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	# RISC-V 32 bit, SiFive E31
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=hifive1b            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# RISC-V 64 bit, the only 64 bit baremetal target
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=maixbit             examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# x86-64 with PE/COFF output
	$(TINYGO) build -size short -o $(SMOKE_OUT).efi -target=uefi-amd64          examples/repl
	@$(MD5SUM) $(SMOKE_OUT).efi
	# aarch64
	$(TINYGO) build             -o $(SMOKE_OUT).nro -target=nintendoswitch      examples/echo2
	@$(MD5SUM) $(SMOKE_OUT).nro
	# cross compilation with cgo
	GOOS=linux GOARCH=arm $(TINYGO) build -size short -o $(SMOKE_OUT).elf       ./testdata/cgo
ifneq ($(STM32), 0)
	# STM32F1, Cortex-M3
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=bluepill            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	# STM32F4, Cortex-M4 with hardware floating point
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=stm32f4disco        examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
endif
ifneq ($(XTENSA), 0)
	# Xtensa LX6
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  examples/adc
	@$(MD5SUM) $(SMOKE_OUT).bin
	# Xtensa LX7
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic     examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
endif
ifneq ($(WASM), 0)
	# wasm without a host, so without any imports
	$(TINYGO) build -size short -o $(SMOKE_OUT).wasm -target=wasm-unknown      examples/hello-wasm-unknown
endif

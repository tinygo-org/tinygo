# Smoke tests: check that TinyGo can build a binary for every supported board.

.PHONY: testchdir
testchdir:
	# test 'build' command with{,out} -C argument
	$(TINYGO) build -C testdata/testing/chdir chdir.go && rm testdata/testing/chdir/chdir
	$(TINYGO) build ./testdata/testing/chdir/chdir.go && rm chdir
	# test 'run' command with{,out} -C argument
	EXPECT_DIR=$(PWD)/testdata/testing/chdir $(TINYGO) run -C testdata/testing/chdir chdir.go
	EXPECT_DIR=$(PWD) $(TINYGO) run ./testdata/testing/chdir/chdir.go

SMOKETEST_SUBTARGETS = \
	smoketest-selftest \
	smoketest-examples \
	smoketest-wasm-sim \
	smoketest-nrf \
	smoketest-samd \
	smoketest-renesas \
	smoketest-nxp \
	smoketest-rp2xxx \
	smoketest-pwm-usb \
	smoketest-stm32 \
	smoketest-py32 \
	smoketest-avr \
	smoketest-esp \
	smoketest-bcm \
	smoketest-riscv \
	smoketest-wasm \
	smoketest-picolibc \
	smoketest-flags

.PHONY: smoketest $(SMOKETEST_SUBTARGETS)

# Build a binary for every supported board. Run `make -j smoketest` to
# build the groups in parallel.
smoketest: testchdir $(SMOKETEST_SUBTARGETS)

# Each group writes to its own output name so that a parallel build does
# not let one group overwrite the output of another.
SMOKE_OUT = build/smoke/test

build/smoke:
	@mkdir -p build/smoke

smoketest-selftest: | build/smoke
	$(TINYGO) version
	$(TINYGO) targets > /dev/null
	# regression test for #2892
	cd testdata/testing/recurse && ($(TINYGO) test ./... > recurse.log && cat recurse.log && test $$(wc -l < recurse.log) = 2 && rm recurse.log)
	# compile-only platform-independent examples
	cd testdata/text/template/smoke && $(TINYGO) test -c && rm -f smoke.test
	# regression test for #2563
	cd testdata/os/smoke && $(TINYGO) test -c -target=pybadge && rm smoke.test

smoketest-examples: SMOKE_OUT = build/smoke/examples
smoketest-examples: | build/smoke
	# test all examples (except pwm)
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pga2350             examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/adc
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/blinky2
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/button
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/button2
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/echo2
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=circuitplay-express examples/i2s
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/i2s-tone
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/memstats
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microbit            examples/microbit-blink
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/pininterrupt
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nano-rp2040         examples/rtcinterrupt
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico                examples/pwm-interrupt
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/systick
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/test
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            examples/time-offset
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=wioterminal         examples/hid-mouse
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=wioterminal         examples/hid-keyboard
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-rp2040      examples/i2c-target
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-rp2040      examples/watchdog
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2               examples/reset
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10056            examples/reset
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=itsybitsy-m4        examples/reset
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-l432kc       examples/reset
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-h753zi       examples/reset
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-rp2040      examples/device-id
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico                examples/hwrng
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2               examples/hwrng
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=itsybitsy-m4        examples/hwrng
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-l432kc       examples/hwrng
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2-ice           examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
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

smoketest-nrf: SMOKE_OUT = build/smoke/nrf
smoketest-nrf: | build/smoke
	# test all targets/boards
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040-s132v6     examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microbit            examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microbit            ./testdata/pinner.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microbit-s110v8     examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microbit-v2         examples/microbit-blink
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microbit-v2         examples/i2s-tone
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microbit-v2-s113v7  examples/microbit-blink
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microbit-v2-s140v7  examples/microbit-blink
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nrf52840-mdk        examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nrf52840-mdk        examples/embed
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=btt-skr-pico        examples/uart
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10031            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=reelboard           examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=reelboard           examples/blinky2
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10056            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10056            examples/blinky2
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10059            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10059            examples/blinky2
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=bluemicro840        examples/blinky2
	@$(MD5SUM) $(SMOKE_OUT).hex

smoketest-samd: SMOKE_OUT = build/smoke/samd
smoketest-samd: | build/smoke
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=itsybitsy-m0        examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=itsybitsy-m0        examples/i2s-tone
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-m0          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-zero        examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-zero        examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=trinket-m0          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=gemma-m0            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=circuitplay-express examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=circuitplay-bluefruit examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=circuitplay-express examples/i2s
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=clue-alpha          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).gba -target=gameboy-advance     examples/gba-display
	@$(MD5SUM) $(SMOKE_OUT).gba
	$(TINYGO) build -size short -o $(SMOKE_OUT).gba -target=gameboy-advance     ./testdata/atomicvalue.go
	@$(MD5SUM) $(SMOKE_OUT).gba
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=grandcentral-m4     examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=itsybitsy-m4        examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-m4          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-m4          examples/embed
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=matrixportal-m4     examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pybadge             examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=metro-m4-airlift    examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pyportal            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=particle-argon      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=particle-boron      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=particle-xenon      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pinetime            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=x9pro               examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10056-s140v7     examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10059-s140v7     examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=reelboard-s140v7    examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=wioterminal         examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pygamer             examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=xiao                examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=xiao-ble-plus       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=rak4631             examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=circuitplay-express examples/dac
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pyportal            examples/dac
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-nrf52840  	examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-nrf52840-sense examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=itsybitsy-nrf52840  examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=itsybitsy-nrf52840  examples/i2s-tone
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=qtpy                examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-due         examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-due         examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex

smoketest-renesas: SMOKE_OUT = build/smoke/renesas
smoketest-renesas: | build/smoke
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-minima examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-wifi examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-nano-r4 examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-minima examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-wifi examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-nano-r4 examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-minima examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-wifi examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-nano-r4 examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-minima examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-wifi examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-nano-r4 examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-minima examples/device-id
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-minima examples/adc
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-minima examples/temp
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-nano-r4 examples/pininterrupt
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-r4-wifi examples/pininterrupt
	@$(MD5SUM) $(SMOKE_OUT).hex

smoketest-nxp: SMOKE_OUT = build/smoke/nxp
smoketest-nxp: | build/smoke
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=teensy41            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=teensy40            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=teensy36            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=teensy36            examples/repl
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=teensy32            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=teensy32            examples/repl
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=tessel1             examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=tessel1             examples/repl
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=tessel1             examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=teensy41            examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=teensy40            examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=p1am-100            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=atsame54-xpro       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=atsame54-xpro       examples/can
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-m4-can      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-m4-can      examples/caninterrupt
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-nano33      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-mkrwifi1010 examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-m0          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-m0          examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-m0          examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).hex

smoketest-rp2xxx: SMOKE_OUT = build/smoke/rp2xxx
smoketest-rp2xxx: | build/smoke
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico                examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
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
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico-w              examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nano-33-ble         examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nano-rp2040         examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-rp2040 		examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=qtpy-rp2040         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=kb2040              examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=macropad-rp2040 	examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=badger2040          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=badger2040-w        examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=tufty2040           examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=thingplus-rp2040    examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=xiao-rp2040         examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=waveshare-rp2040-zero examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=waveshare-rp2040-pizero examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=challenger-rp2040    examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=trinkey-qt2040      examples/temp
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=gopher-badge      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=gopher-arcade      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=ae-rp2040           examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=thumby              examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2               examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2               examples/embed
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2-w             examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2-w             examples/repl
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=tiny2350            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=badger2350          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=blinky2350          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico-plus2          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico-plus2          examples/psram
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=rp2350b-mini-a      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=rp2350b-mini-a      examples/psram
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=tufty2350          examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=waveshare-rp2350-pizero examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=metro-rp2350        examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=waveshare-rp2040-tiny examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=vicharak_shrike-lite examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=xiao-rp2350        examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex

smoketest-pwm-usb: SMOKE_OUT = build/smoke/pwm-usb
smoketest-pwm-usb: | build/smoke
	# test pwm
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=itsybitsy-m0        examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=itsybitsy-m4        examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-m4          examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	# test usb
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-nrf52840    examples/hid-keyboard
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=circuitplay-express examples/hid-keyboard
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-nrf52840    examples/usb-midi
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico    			examples/usb-storage
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2    			examples/usb-storage
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nrf52840-s140v6-uf2-generic	examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).hex

smoketest-stm32: SMOKE_OUT = build/smoke/stm32
smoketest-stm32: | build/smoke
ifneq ($(STM32), 0)
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=bluepill            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-stm32f405   examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=lgt92               examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-f103rb       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-f401re       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-f722ze       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-h753zi       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-l031k6       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-l031k6       examples/watchdog
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-l432kc       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-l476rg       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-l552ze       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-wl55jc       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=stm32f4disco        examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=stm32f4disco        examples/blinky2
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=stm32f4disco-1      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=stm32f4disco-1      examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-f401re       examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=stm32f469disco      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=lorae5              examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=swan                examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=mksnanov3           examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=stm32l0x1           examples/serial
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=stm32u031           examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-q       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-q       examples/serial
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno-q       examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nucleo-g0b1re       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
endif

smoketest-py32: SMOKE_OUT = build/smoke/py32
smoketest-py32: | build/smoke
ifneq ($(PY32), 0)
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=embedfire-py32f030  examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=embedfire-py32f030  examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=embedfire-py32f002b examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=embedfire-py32f002b examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f002bx5         ./testdata/py32-uart
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f003x6         ./testdata/py32-uart
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f030x8         ./testdata/py32-uart
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f403xb         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f030x8 -gc=leaking examples/watchdog
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32l090xb -gc=leaking examples/watchdog
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f403xb -gc=leaking examples/watchdog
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
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32e407xc         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f410xb         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32t020x5         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f001cx4        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f002ax5        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f002cx5        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f002xx5        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f002zx4        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f021x8         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f031x8         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f032x8         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f040cxb        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f040epxb       examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f040exb        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f040xb         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f071cxb        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f071exb        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f071xb         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f072cxb        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f072exb        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32f072xb         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32l020x5         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32l090xb         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32m010x5         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32m020x6         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32m030x8         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32m031x8         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32m070cxb        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32m070xb         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32md310x8        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32md320x8        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32md410x8        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32md420x8        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32md430x8        examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32t090xb         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=py32t092xc         examples/echo
	@$(MD5SUM) $(SMOKE_OUT).hex
endif

smoketest-avr: SMOKE_OUT = build/smoke/avr
smoketest-avr: | build/smoke
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino             examples/embed
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=atmega328pb         examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-mega1280    examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-mega2560    examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=atmega1284p         examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno         examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-leonardo    examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-leonardo    examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-leonardo    examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-leonardo    ./testdata/pinner.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno         examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno         examples/repl
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-uno -scheduler=tasks  examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-mega1280    examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-mega1280    examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-nano        examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microview           examples/serial
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=attiny1616          examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=digispark           examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=digispark           examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=digispark           examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=digispark           examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=digispark -gc=leaking examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex

smoketest-esp: SMOKE_OUT = build/smoke/esp
smoketest-esp: | build/smoke
ifneq ($(XTENSA), 0)
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-generic       examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-generic -scheduler=cores examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-generic -scheduler=cores examples/core-assign
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  examples/adc
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  examples/watchdog
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  examples/reset
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  examples/flash
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2 -scheduler=cores examples/flash
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-generic     examples/reset
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic     examples/reset
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c6        examples/reset
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  examples/hwrng
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-generic     examples/hwrng
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-generic     examples/watchdog
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic     examples/watchdog
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c6        examples/watchdog
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c3        examples/deepsleep
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3        examples/deepsleep
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c6        examples/deepsleep
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5        examples/deepsleep
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c3        examples/rmt
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3        examples/rmt
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c6        examples/rmt
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5        examples/rmt
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  examples/rmt
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  examples/deepsleep
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).uf2 -target=pico2              examples/deepsleep
	@$(MD5SUM) $(SMOKE_OUT).uf2
	$(TINYGO) build -size short -o $(SMOKE_OUT).uf2 -target=pico               examples/deepsleep
	@$(MD5SUM) $(SMOKE_OUT).uf2
	$(TINYGO) build -size short -o $(SMOKE_OUT).uf2 -target=xiao-ble           examples/deepsleep
	@$(MD5SUM) $(SMOKE_OUT).uf2
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=lorae5             examples/deepsleep
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  examples/touch
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-supermini   examples/touch
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-generic     examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic     examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic -scheduler=cores examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic -scheduler=cores examples/core-assign
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-generic     examples/flash
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic     examples/flash
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic -scheduler=cores examples/flash
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic     examples/repl
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-mini32      	examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=adafruit-esp32-feather-v2 examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=lilygo-t3-v1.6.1 examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-psram       examples/psram
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-supermini   examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-supermini   examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=nodemcu             examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target m5stack-core2       examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target m5stack             examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target m5stamp-s3a         examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target m5stamp-fly         examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target m5stick-c           examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=m5stick-c-plus2 examples/psram
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=m5stick-c-plus2 examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target m5paper             examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target mch2022             examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	# esp32c5-devkitc-1
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c5-devkitc-1 	examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c5-devkitc-1 	examples/serial
	@$(MD5SUM) $(SMOKE_OUT).bin
	# xiao-esp32c5
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5      	examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5      	examples/echo
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5      	examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5      	examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5      	examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5      	examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5      	examples/adc
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5      	examples/flash
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5      	examples/watchdog
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c5      	examples/i2s-tone
	@$(MD5SUM) $(SMOKE_OUT).bin
	# xiao-esp32c6
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c6      	examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c6   		examples/flash
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c6   		examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c6   		examples/i2s-tone
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c6   		examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c6   		examples/adc
	@$(MD5SUM) $(SMOKE_OUT).bin
	# waveshare-esp32c6-lcd-1.47
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=waveshare-esp32c6-lcd-1.47 examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=waveshare-esp32c6-lcd-1.47 examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).bin
	# esp32h2-devkitm-1
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32h2-devkitm-1 	examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32h2-devkitm-1 	examples/serial
	@$(MD5SUM) $(SMOKE_OUT).bin
	# esp32p4-module-devkit
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32p4-module-devkit 	examples/serial
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32p4-module-devkit 	examples/embed
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32p4-module-devkit -scheduler=cores examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32p4-module-devkit -scheduler=cores examples/core-assign
	# crowpanel-esp32p4-10-1
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=crowpanel-esp32p4-10-1	examples/psram
	@$(MD5SUM) $(SMOKE_OUT).bin
	# xiao-esp32s3
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3   		examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3   		examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3   		examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3   		examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3   		examples/adc
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32s3   		examples/i2s-tone
	@$(MD5SUM) $(SMOKE_OUT).bin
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
	# esp32s3-supermini
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-supermini	    examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-supermini	    examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-supermini	    examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-supermini   	examples/adc
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-box-3       examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=feather-esp32s3-tft examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-n16r8-devkit examples/psram
	@$(MD5SUM) $(SMOKE_OUT).bin
endif

smoketest-bcm: SMOKE_OUT = build/smoke/bcm
smoketest-bcm: | build/smoke
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-zero-w  examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-zero-w -serial=uart examples/repl
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-zero-w  examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-2b      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-2b -serial=uart examples/repl
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-2b      examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-2b -scheduler=cores -gc=leaking examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-3b      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-3b -serial=uart examples/repl
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-3b      examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-3b -scheduler=cores -gc=leaking examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-4b      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-4b -serial=uart examples/repl
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-4b      examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-4b -scheduler=cores -gc=leaking examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-1b      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-1b -serial=uart examples/repl
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-1b      examples/bcm-mailbox
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=beaglebone-black   examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=beaglebone-black -serial=uart examples/repl
	@$(MD5SUM) $(SMOKE_OUT).elf
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=beaglebone-black   examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).elf

smoketest-riscv: SMOKE_OUT = build/smoke/riscv
smoketest-riscv: | build/smoke
	# esp32c3-supermini
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-supermini	    examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-supermini	    examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-supermini	    examples/mcp3008
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-supermini   	examples/pwm
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-supermini   	examples/adc
	@$(MD5SUM) $(SMOKE_OUT).bin

	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp-c3-32s-kit      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=qtpy-esp32c3        examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=m5stamp-c3          examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=m5stamp-c3          examples/i2c-scan
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c3        examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=xiao-esp32c3        examples/i2s-tone
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-c3-devkit-rust-1 examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-12f         examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).bin

	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=makerfabs-esp32c3spi35 examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).bin
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=hifive1b            examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=nanoch32v003        examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=maixbit             examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=maixbit             ./testdata/math.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=tkey                examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=elecrow-rp2040      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=elecrow-rp2350      examples/blinky1
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=hw-651              examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=hw-651-s110v8       examples/machinetest
	@$(MD5SUM) $(SMOKE_OUT).hex

smoketest-wasm: SMOKE_OUT = build/smoke/wasm
smoketest-wasm: | build/smoke
ifneq ($(WASM), 0)
	$(TINYGO) build -size short -o $(SMOKE_OUT).wasm -target=wasm                examples/wasm/export
	$(TINYGO) build -size short -o $(SMOKE_OUT).wasm -target=wasm                examples/wasm/main
	$(TINYGO) build -size short -o $(SMOKE_OUT).wasm -target=wasm                ./testdata/interface-noimport.go
	$(TINYGO) build -size short -o $(SMOKE_OUT).wasm -target=wasm-unknown        examples/hello-wasm-unknown
	$(TINYGO) build -size short -o $(SMOKE_OUT).wasm -target=wasm-unknown -opt=2 ./testdata/wasm-unknown-opt
endif

# The picolibc math functions on one target for each architecture.
smoketest-picolibc: SMOKE_OUT = build/smoke/picolibc
smoketest-picolibc: | build/smoke
	# AVR
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-mega2560    ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	# ARMv4T
	$(TINYGO) build -size short -o $(SMOKE_OUT).gba -target=gameboy-advance     ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).gba
	# ARMv6
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-1b      ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).elf
	# ARMv6-M
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=microbit            ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	# ARMv7-A
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-2b      ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).elf
	# ARMv7-M
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=arduino-due         ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	# ARMv7E-M with single precision floating point
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=feather-m4          ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	# ARMv7E-M with double precision floating point
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=teensy41            ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	# ARMv8-A
	$(TINYGO) build -size short -o $(SMOKE_OUT).elf -target=raspberrypi-3b      ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).elf
	# ARMv8-A, 64 bit
	$(TINYGO) build -size short -o $(SMOKE_OUT).nro -target=nintendoswitch      ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).nro
	# ARMv8-M
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico2               ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	# RISC-V 32 bit
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32c3-supermini   ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).bin
	# RISC-V 64 bit
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=maixbit             ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	# x86-64
	$(TINYGO) build -size short -o $(SMOKE_OUT).efi -target=uefi-amd64          ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).efi
ifneq ($(XTENSA), 0)
	# Xtensa LX6
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32-coreboard-v2  ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).bin
	# Xtensa LX7
	$(TINYGO) build -size short -o $(SMOKE_OUT).bin -target=esp32s3-generic     ./testdata/picolibc-math.go
	@$(MD5SUM) $(SMOKE_OUT).bin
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
	$(TINYGO) build             -o $(SMOKE_OUT).nro -target=nintendoswitch      ./testdata/atomicvalue.go
	@$(MD5SUM) $(SMOKE_OUT).nro
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040 -opt=0     ./testdata/stdlib.go
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build             -o $(SMOKE_OUT).nro -target=nintendoswitch      ./testdata/timeoffset.go
	@$(MD5SUM) $(SMOKE_OUT).nro
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pca10040            ./testdata/atomic-sub
	@$(MD5SUM) $(SMOKE_OUT).hex
	$(TINYGO) build -size short -o $(SMOKE_OUT).hex -target=pico                ./testdata/atomic-sub
	@$(MD5SUM) $(SMOKE_OUT).hex
	GOOS=linux GOARCH=arm $(TINYGO) build -size short -o $(SMOKE_OUT).elf       ./testdata/cgo
	GOOS=linux GOARCH=mips    $(TINYGO) build -size short -o $(SMOKE_OUT).elf   ./testdata/cgo
	GOOS=linux GOARCH=riscv64 $(TINYGO) build -size short -o $(SMOKE_OUT).elf   ./testdata/cgo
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
	cd testdata/testing/recurse && ($(TINYGO) test ./... > recurse.log && cat recurse.log && test $$(wc -l < recurse.log) = 2 && rm recurse.log)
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

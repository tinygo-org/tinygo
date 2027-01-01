# Programs that the binary size workflow compares between dev and a PR.

SIZEDIFF_OUT = build/sizediff.elf

ESPRADIO ?= espradio

# Esplink.NetConnect returns early on an empty SSID, so without one the netlink examples do not link the radio.
ESPRADIO_LDFLAGS = -ldflags="-X main.ssid=ssid -X main.password=password"

.PHONY: sizediff sizediff-espradio
sizediff: $(if $(wildcard $(ESPRADIO)/go.mod),sizediff-espradio)
	@mkdir -p build
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=hifive1b        examples/echo
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=microbit        examples/serial
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=wioterminal     examples/pininterrupt
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=pico            examples/serial
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=pico            examples/serial
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=pico2           examples/serial
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=pico2           examples/serial
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=esp32c3-generic examples/serial
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=esp32c3-generic examples/serial
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=xiao-esp32c5    examples/blinky1
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=crowpanel-esp32p4-10-1 examples/blinky1
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/slice
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/slice
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/defer
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/contains
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=pico2           examples/size/contains
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/string-compare
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/string-compare
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=pico2           examples/size/os
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=pico2           examples/size/os
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=pico2           examples/size/timer
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=pico2           examples/size/timer
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/corpus
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/corpus
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=riscv-qemu      examples/size/corpus
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=riscv-qemu      examples/size/corpus
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/init-recover
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/init-recover
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=pico2           examples/size/init-regexp
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=pico2           examples/size/init-regexp
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/init-crc
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/init-crc
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/init-map
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/init-map
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/init-errors
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/init-errors
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/init-config
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/init-config
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/init-strings
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/init-strings
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/reflect-call
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/reflect-call
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=arduino         examples/size/format-float
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/format-float
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu -tags=tinygo.pow10 examples/size/format-float
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=riscv-qemu      examples/size/format-float
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=riscv-qemu -tags=tinygo.pow10 examples/size/format-float
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=arduino         examples/size/interface-embed
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/interface-embed
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=riscv-qemu      examples/size/interface-embed
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=arduino         examples/size/interface-field
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/interface-field
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=riscv-qemu      examples/size/interface-field
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=arduino         examples/size/interface-param
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/interface-param
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=riscv-qemu      examples/size/interface-param
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=cortex-m-qemu   examples/size/rangefunc
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=2 -target=cortex-m-qemu   examples/size/rangefunc
	$(TINYGO) build -size short -o $(SIZEDIFF_OUT) -opt=z -target=riscv-qemu      examples/size/rangefunc

sizediff-espradio: export CGO_CFLAGS_ALLOW = -fno-short-enums
sizediff-espradio:
	@mkdir -p $(ESPRADIO)/build
	$(TINYGO) build -C $(ESPRADIO) -size short -o $(SIZEDIFF_OUT) -target=xiao-esp32c6 ./examples/scan
	$(TINYGO) build -C $(ESPRADIO) -size short -o $(SIZEDIFF_OUT) -target=xiao-esp32c6 ./examples/http-no-allocs
	$(TINYGO) build -C $(ESPRADIO) -size short -o $(SIZEDIFF_OUT) -target=xiao-esp32c6 $(ESPRADIO_LDFLAGS) ./examples/http-stdlib
	$(TINYGO) build -C $(ESPRADIO) -size short -o $(SIZEDIFF_OUT) -target=xiao-esp32s3 ./examples/scan
	$(TINYGO) build -C $(ESPRADIO) -size short -o $(SIZEDIFF_OUT) -target=xiao-esp32s3 ./examples/http-no-allocs
	$(TINYGO) build -C $(ESPRADIO) -size short -o $(SIZEDIFF_OUT) -target=xiao-esp32s3 $(ESPRADIO_LDFLAGS) ./examples/http-stdlib

# PY32 target generator

This command generates TinyGo target JSON and linker scripts for Puya PY32
microcontrollers. Run it from the repository root:

```sh
make gen-target-py32
```

The normalized [device table](devices.csv) was derived from the `<device>` and
`<variant>` leaves in the official Puya CMSIS-Pack PDSC files. Memory values are
the inherited default `IROM1` and `IRAM1` regions. The three PY32E407 parts have
multiple adjacent default RAM regions; their linker definitions combine those
regions into one contiguous RAM range.

The table contains 87 concrete devices associated with 40 SVD families. The
pack also supplies `PY32F001xx.svd` without a corresponding PDSC device, so the
generator creates its family target but cannot create a concrete memory target.
Together these inputs produce family targets for all 41 available SVDs.

Cortex-M0+ families inherit `py32`; PY32E407, PY32F403, and PY32F410 families
inherit `py32-m4`, which uses TinyGo's standard soft-float Cortex-M4 ABI. Targets
whose SVD has no `GPIO.AFRH` register receive the `py32_no_gpio_afrh` build tag.

Puya's SVDs are inconsistent about GPIO `groupName`: some describe identical
ports as `GPIOA_Type`, `GPIOB_Type`, and so on, while others use one
`GPIO_Type`. The `py32-svd` updater validates the register structures and
patches the published SVDs to use the common `GPIO` group. This is a correction
to the vendor metadata, not a target capability, so neither TinyGo's generic
SVD generator nor the target build tags need PY32-specific handling for it.

Real register-layout differences are selected by generated capability tags.
These cover the `OSPEEDR`/`OSPDDER` GPIO spelling, RCC GPIO and UART clock
registers, `USART` versus `UART` blocks, split USART receive/transmit data
registers, and HSI selector availability. Keep these classifications in the
target generator rather than adding long family expressions to machine files.

All concrete target JSON files and linker scripts are generated so inheritance,
memory definitions, and stack sizes remain consistent. Verified flashing
commands are preserved in the generator; other targets omit them until a
compatible programmer identifier is known.

The system and interrupt stack is sized from available RAM: targets with up to
4 KiB use 1 KiB, targets with up to 16 KiB use 2 KiB, and larger targets use
4 KiB. This linker-defined stack is distinct from goroutine fallback stacks
selected by TinyGo's `--stack-size` option.

## Machine support status

### PY32F403 native USB

The `py32f403_usb` tag enables the native indexed-FIFO USB driver.
Applications supply a clock configuration that provides 48 MHz to USB.
The port defines no board pins or assigned USB identity.

Set the `machine/usb` identity globals, descriptors, and endpoint handlers before
calling `machine.USBDev.Configure`.
The vendor ID must be nonzero.
Each data endpoint has one shared 64-byte FIFO.
Use different endpoint numbers for IN and OUT data.
The driver supports control transfers and bulk/interrupt data endpoints.
It does not enable CDC automatically.

`SendUSBInPacket` copies one packet and returns false while its endpoint is busy.
`DelayRxHandler` can retain an OUT packet until `AckUsbOutTransfer` releases it.
USB callbacks run in interrupt context.
Queue application work instead of processing it in the callback.
Use `USBConfigurationGeneration` to discard work after reset or reconfiguration.

The driver requires a 72 MHz PLL from the internal 8 MHz HSI or a 12 MHz HSE.
Clock initialization is a prerequisite, not part of this USB driver.
With HSI8, the driver selects the separate HSI48 USB clock.
The clock calibration controller trims HSI48 against 1 kHz USB start-of-frame
packets. Calibration starts when those packets arrive.
The driver does not wait for synchronization before enabling USB.
With HSE12, the driver retains the PLL-divided USB clock.

The internal-RC path passed enumeration and ten application bulk-command cycles
on one PY32F403 device.
The calibration controller reported successful USB synchronization without an error.
Other USB states, environmental clock accuracy, and sustained traffic remain unverified.
The driver uses the documented USB clock/reset sequence from reference manual
chapter 23 and the vendor SDK.
Those sources do not specify a D+ attach pull-up control.
Verify USB attachment, clock accuracy, enumeration, reset recovery, and transfer
timing on the application hardware.

### Other peripherals and targets

A minimal program compiles for all 87 concrete targets. GPIO, RCC, runtime
clock setup, and the default serial block are selected according to each SVD's
register layout. This is compile-time coverage, not hardware validation for
every device. In particular, PY32F410 SVD interrupt metadata stops before the
serial interrupts, so its default USART is configured without receive
interrupts rather than assigning an unverified IRQ number. The M4 SVDs also do
not expose the M0+ `ICSCR.HSI_FS` selector, so the runtime preserves their reset
clock configuration and initially reports the vendor-defined 8 MHz reset
frequency. Custom clock HALs must update TinyGo's internal clock state, then
reconfigure SysTick and frequency-dependent peripherals.


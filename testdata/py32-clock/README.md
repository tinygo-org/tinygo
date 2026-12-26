# PY32 clock checks

This fixture checks the startup frequency and factory trim of the internal
high-speed oscillator (HSI) on devices that need a software trim load.
The PY32F403 loads its factory trim in hardware.
The PY32E407 vendor startup does not load a separate HSI trim value.

## Factory calibration

| Devices | HSI frequency | Factory address |
| --- | --- | --- |
| F001C | 24 MHz | `0x1fff0088` |
| F002A, F003, F021, F030, F031, M020, M030, M031, MD310, MD320, MD410, MD420, MD430 | 24 MHz | `0x1fff0f10` |
| F002B, F002X, F002Z, L020, M010, T020 | 24 MHz | `0x1fff0100` |
| F002C | 24 MHz | `0x1fff0108` |
| F032 | 8 MHz | `0x1fff1100` |
| F040, F071, F072, M070 and their variants | 24 MHz | `0x1fff3220` |
| L090, T090, T092 | 24 MHz | `0x1fff1e10` |
| F410 | 8 MHz | `0x1fff1200` |

The [Puya device packs](../../lib/py32-svd/packs.json) contain the startup code
and register definitions for these devices.
The PY32F030 reference manual v1.3, sections 4.5.1 and 8.6.2, describes
the F030 calibration.
The F07x reference manual gives conflicting 24 MHz addresses.
The factory table and Puya's F040, F071, F072 and M070 HAL headers agree
on `0x1fff3220`.

The [PY107](https://github.com/leonlee-scut/JFlash_Devices_Gen/blob/1410114fa4178bccc6a72656c495c60507317a54/JLinkDevices/Puya/PY32F0xx/Flash/PY107xx_Flash/FlashPrg.c)
and [PY108](https://github.com/leonlee-scut/JFlash_Devices_Gen/blob/1410114fa4178bccc6a72656c495c60507317a54/JLinkDevices/Puya/PY32F0xx/Flash/PY108xx_Flash/FlashPrg.c)
flash algorithms specify the F001C and F002C calibration fields.
Their frequency selector widths and values differ from the generated Go
register definitions.

The [PY32F032 datasheet](https://www.lcsc.com/datasheet/C54431756.pdf),
section 2.4, specifies an 8 MHz HSI.
The [Puya HAL](https://github.com/OpenPuya/PY32F032_Firmware/blob/36cb236dc170000e7d4fa8b5605710e40c76bde7/Drivers/PY32F032_HAL_Driver/Inc/py32f032_hal_rcc.h)
defines its 8 MHz calibration address.
The same header contains a commented-out 24 MHz calibration definition.
The runtime reports an 8 MHz CPU clock for this device.

The [PY32E407-specific HSI example](https://github.com/OpenPuya/PY32E407_Firmware/blob/2f2cb9c41ed32054da327a4261f0511d8f1b2399/Projects/PY32E407-STK/Example_LL/RCC/RCC_HSI_OUTPUT/Src/main.c)
uses a 16 MHz HSI.
The older generic E4 device pack specifies 8 MHz.
The runtime reports 16 MHz for the PY32E407.

## Hardware check

Build the hardware check with RTT output. For example:

```sh
tinygo build -target=py32f030x8 -serial=rtt -o clock.elf ./testdata/py32-clock
```

Flash the image to a board with a device in the factory calibration table.
After a cold start, the RTT output must include `PY32 HSI calibration OK`.
The check compares the register fields and the reported CPU frequency.
It does not measure the oscillator frequency.
For PY32E407, the output must include `PY32E407 reported HSI frequency OK`.

Use a power cycle for the startup check.
Disconnect any debugger power source before you remove the board supply.
A flash loader can set the correct trim before the application starts.
On the PY32F030, a software reset does not clear `RCC_ICSCR`.
This can hide the startup error.

For a repeatable serial wire debug (SWD) regression check on a device in the
factory calibration table, halt the processor.
Change only the HSI trim field to a different valid factory trim.
Then reset and run the processor without programming flash again.
Startup must restore the trim and keep the unrelated register fields.
Do not write to the factory calibration memory.

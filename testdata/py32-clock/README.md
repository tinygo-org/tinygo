# PY32 clock checks

This fixture builds for the PY32 clock profiles in `make smoketest-py32`.
On PY32F030, it also checks the startup HSI frequency selection and factory trim.
HSI is the internal high-speed oscillator.

Build the hardware check with RTT output:

```sh
tinygo build -target=py32f030x8 -serial=rtt -o clock.elf ./testdata/py32-clock
```

Flash the image to a compatible PY32F030 board.
After a cold start, the RTT output must include `PY32F030 HSI calibration OK`.
The check panics if startup did not load the factory 24 MHz calibration.

Use a power cycle for the startup check.
Disconnect any debugger power source before you remove the board supply.
A flash loader can set the correct trim before the application starts.
A software reset does not clear `RCC_ICSCR`, so it can hide this startup error.

For a repeatable SWD regression check, halt the processor and change only
`RCC_ICSCR.HSI_TRIM` to a different valid factory trim.
Then reset and run the processor without programming flash again.
Startup must restore the 24 MHz trim and keep the other `RCC_ICSCR` fields.
Do not write to the factory calibration memory.

The register behavior is specified in the PY32F030 reference manual v1.3,
sections 4.5.1 and 8.6.2.

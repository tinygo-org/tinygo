//go:build nrf && softdevice

package machine

import (
	"device/arm"
	"device/nrf"

	"errors"
	"internal/byteorder"
)

// avoid a heap allocation in GetRNG.
var (
	bytesAvailable uint8
	buf            [4]uint8

	errNotEnoughRandomData = errors.New("rng: not enough random data available")
)

// GetRNG returns 32 bits of non-deterministic random data based on internal thermal noise.
// According to Nordic's documentation, the random output is suitable for cryptographic purposes.
func GetRNG() (ret uint32, err error) {
	// First check whether the SoftDevice is enabled.
	// sd_rand_application_bytes_available_get cannot be called when the SoftDevice is not enabled.
	if !nrf.IsSoftDeviceEnabled() {
		return getRNG()
	}

	nrf.SDRandApplicationBytesAvailableGet(&bytesAvailable)
	if bytesAvailable < 4 {
		return 0, errNotEnoughRandomData
	}
	nrf.SDRandApplicationVectorGet(&buf, 4)

	return byteorder.LEUint32(buf[:]), nil
}

// tinygo.org/x/bluetooth keeps its bonds in the last 4 KB of the flash data
// area, so Flash leaves it out.
const sdReservedFlash = 4096

func flashEnd() uintptr {
	return FlashDataEnd() - sdReservedFlash
}

const (
	sdErrorBusy       = 17 // NRF_ERROR_BUSY
	sdEvtFlashSuccess = 2  // NRF_EVT_FLASH_OPERATION_SUCCESS
	sdEvtFlashError   = 3  // NRF_EVT_FLASH_OPERATION_ERROR
	sdFlashTimeout    = 1_000_000_000
	sdFlashOpWrite    = 0
	sdFlashOpErase    = 1
)

// The SoftDevice reads the source until the write completes.
// It must be word aligned, see p_src of sd_flash_write in nrf_soc.h.
//
//go:align 4
var sdFlashBuf [256]byte

var sdEvent uint32

//go:linkname nanotime runtime.nanotime
func nanotime() int64

func sdFlashWrite(address uintptr, p []byte) (int, error) {
	buf := sdFlashBuf[:]
	written := 0
	for written < len(p) {
		// sd_flash_write takes at most one page, see sd_flash_write in nrf_soc.h.
		chunk := min(len(p)-written, len(buf), eraseBlockSizeValue-int(address%eraseBlockSizeValue))
		words := (chunk + 3) / 4
		copy(buf, p[written:written+chunk])
		for i := chunk; i < words*4; i++ {
			buf[i] = 0xff
		}
		if err := sdFlashOp(sdFlashOpWrite, address, uint32(words)); err != nil {
			return written, err
		}
		written += chunk
		address += uintptr(chunk)
	}
	return written, nil
}

func sdFlashPageErase(page uint32) error {
	return sdFlashOp(sdFlashOpErase, uintptr(page), 0)
}

// sdFlashOp starts a flash operation and waits for its SoC event.
// SWI2 is off meanwhile, so the bluetooth event handler does not take the event.
func sdFlashOp(op int, arg uintptr, words uint32) error {
	if nrf.Device == "nrf51" {
		// nrf.SDEvtGet has the nRF52 SVC number.
		return flashError
	}

	irq := uint32(nrf.IRQ_SWI2)
	enabled := arm.NVIC.ISER[irq>>5].Get()&(1<<(irq&0x1F)) != 0
	start := nanotime()
	err := flashError
	for {
		arm.DisableIRQ(irq)
		var result uintptr
		if op == sdFlashOpWrite {
			result = nrf.SDFlashWrite(arg, &sdFlashBuf[0], words)
		} else {
			result = nrf.SDFlashPageErase(uint32(arg))
		}
		if result == 0 {
			err = sdFlashWait(start)
			break
		}
		if enabled {
			arm.EnableIRQ(irq)
		}
		// Another flash operation, such as a bond write, is still running.
		if result != sdErrorBusy || nanotime()-start > sdFlashTimeout {
			return flashError
		}
	}
	if enabled {
		arm.EnableIRQ(irq)
	}
	return err
}

func sdFlashWait(start int64) error {
	for nanotime()-start < sdFlashTimeout {
		for nrf.SDEvtGet(&sdEvent) == 0 {
			switch sdEvent {
			case sdEvtFlashSuccess:
				return nil
			case sdEvtFlashError:
				return flashError
			}
		}
	}
	return flashError
}

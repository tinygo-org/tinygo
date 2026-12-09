//go:build esp32s3 || esp32c3 || esp32c5 || esp32c6

// Shared regI2C-based ADC calibration helpers for ESP32-S3, ESP32-C3 and ESP32-C6.
//
// The SAR ADC trim register layout is identical across these chips. Each chip
// provides writeMask and sarEnable for its own regI2C master, and the ENCAL_GND
// bit positions, which moved on the ESP32-C5.

package machine

// regI2C wraps the internal I2C bus used for SAR ADC calibration registers.
// Fields hold chip-specific parameters.
type regI2C struct {
	// hostID is the I2C_SAR_ADC_HOSTID (1 for ESP32-S3, 0 for ESP32-C3 and ESP32-C6).
	hostID uint8
	// drefInit is the DREF reference value written during calibrationInit
	// (4 for ESP32-S3, 1 for ESP32-C3 and ESP32-C6).
	drefInit uint8
}

// SAR ADC I2C register layout constants shared across ESP32-S3, ESP32-C3 and ESP32-C6.
// Source: ESP-IDF soc/regi2c_saradc.h
const (
	// i2cSarADC is the I2C_SAR_ADC block address on the internal bus.
	i2cSarADC = 0x69

	// DREF (reference) bitfields for ADC1 and ADC2.
	adc1DrefAddr = 0x2
	adc1DrefMSB  = 6
	adc1DrefLSB  = 4
	adc2DrefAddr = 0x5
	adc2DrefMSB  = 6
	adc2DrefLSB  = 4

	// INIT_CODE (offset) high/low for ADC1 and ADC2.
	adc1InitCodeHighAddr = 0x1
	adc1InitCodeHighMSB  = 3
	adc1InitCodeHighLSB  = 0
	adc1InitCodeLowAddr  = 0x0
	adc1InitCodeLowMSB   = 7
	adc1InitCodeLowLSB   = 0
	adc2InitCodeHighAddr = 0x4
	adc2InitCodeHighMSB  = 3
	adc2InitCodeHighLSB  = 0
	adc2InitCodeLowAddr  = 0x3
	adc2InitCodeLowMSB   = 7
	adc2InitCodeLowLSB   = 0

	// adcCalOffsetRange is the binary search upper bound (12-bit full scale).
	adcCalOffsetRange = 4096

	// adcCalTimes is ADC_HAL_CAL_TIMES in ESP-IDF hal/adc_hal_common.c.
	adcCalTimes = 10

	// adcCalMagic in STORE0 marks a calibration code in STORE1.
	adcCalMagic = 0xADC1C401
)

// restoreCalibration returns the code that saveCalibration stored before a reset.
func restoreCalibration() (uint32, bool) {
	store0, store1 := adcCalStore()
	if store0.Get() != adcCalMagic {
		return 0, false
	}
	code := store1.Get()
	return code, code >= adcCalInitMin && code <= adcCalInitMax
}

func saveCalibration(code uint32) {
	store0, store1 := adcCalStore()
	store0.Set(adcCalMagic)
	store1.Set(code)
}

// calibrationInit sets the DREF reference for the selected ADC unit to
// the chip-specific init value before running self-calibration.
// Corresponds to adc_ll_calibration_init() in ESP-IDF.
func (r regI2C) calibrationInit(adcN uint8) {
	if adcN == 0 {
		r.writeMask(adc1DrefAddr, adc1DrefMSB, adc1DrefLSB, r.drefInit)
	} else {
		r.writeMask(adc2DrefAddr, adc2DrefMSB, adc2DrefLSB, r.drefInit)
	}
}

// calibrationPrepare enables ENCAL_GND so that the ADC input is
// internally shorted to ground during self-calibration.
// Corresponds to the ENCAL_GND part of adc_ll_calibration_prepare().
func (r regI2C) calibrationPrepare(adcN uint8) {
	if adcN == 0 {
		r.writeMask(adc1EncalGndAddr, adc1EncalGndMSB, adc1EncalGndLSB, 1)
	} else {
		r.writeMask(adc2EncalGndAddr, adc2EncalGndMSB, adc2EncalGndLSB, 1)
	}
}

// calibrationFinish clears ENCAL_GND to reconnect the ADC input to the
// external pad after self-calibration.
// Corresponds to adc_ll_calibration_finish() in ESP-IDF.
func (r regI2C) calibrationFinish(adcN uint8) {
	if adcN == 0 {
		r.writeMask(adc1EncalGndAddr, adc1EncalGndMSB, adc1EncalGndLSB, 0)
	} else {
		r.writeMask(adc2EncalGndAddr, adc2EncalGndMSB, adc2EncalGndLSB, 0)
	}
}

// setCalibrationParam writes the INIT_CODE (offset trim) for the selected
// ADC unit via the regI2C bitfields.
// Corresponds to adc_ll_set_calibration_param() in ESP-IDF.
func (r regI2C) setCalibrationParam(adcN uint8, param uint32) {
	msb := uint8(param >> 8)
	lsb := uint8(param & 0xFF)
	if adcN == 0 {
		r.writeMask(adc1InitCodeHighAddr, adc1InitCodeHighMSB, adc1InitCodeHighLSB, msb)
		r.writeMask(adc1InitCodeLowAddr, adc1InitCodeLowMSB, adc1InitCodeLowLSB, lsb)
	} else {
		r.writeMask(adc2InitCodeHighAddr, adc2InitCodeHighMSB, adc2InitCodeHighLSB, msb)
		r.writeMask(adc2InitCodeLowAddr, adc2InitCodeLowMSB, adc2InitCodeLowLSB, lsb)
	}
}

// calibrateBinarySearch runs the ADC self-calibration binary search loop.
// It performs adcCalTimes rounds of binary search to find the optimal offset
// code, drops the min/max outliers, and returns the rounded mean of the
// remaining values. This matches adc_hal_self_calibration() in ESP-IDF.
//
// The readADC callback must perform a single conversion using the target's
// oneshot path (SENS or APB_SARADC) and return the raw 12-bit result.
// During calibration, ENCAL_GND is active so the ADC reads its internal ground.
func (r regI2C) calibrateBinarySearch(adcN uint8, readADC func() uint32) uint32 {
	var codeList [adcCalTimes]uint32
	var codeSum uint32

	for rpt := 0; rpt < adcCalTimes; rpt++ {
		codeH := uint32(adcCalOffsetRange)
		codeL := uint32(0)
		chkCode := (codeH + codeL) / 2
		r.setCalibrationParam(adcN, chkCode)
		selfCal := readADC()

		for codeH-codeL > 1 {
			if selfCal == 0 {
				codeH = chkCode
			} else {
				codeL = chkCode
			}
			chkCode = (codeH + codeL) / 2
			r.setCalibrationParam(adcN, chkCode)
			selfCal = readADC()
			if codeH-codeL == 1 {
				chkCode++
				r.setCalibrationParam(adcN, chkCode)
				selfCal = readADC()
			}
		}
		codeList[rpt] = chkCode
		codeSum += chkCode
	}

	// Drop min and max outliers, then average with IDF-style rounding.
	codeMin := codeList[0]
	codeMax := codeList[0]
	for i := 0; i < adcCalTimes; i++ {
		if codeList[i] < codeMin {
			codeMin = codeList[i]
		}
		if codeList[i] > codeMax {
			codeMax = codeList[i]
		}
	}
	remaining := codeSum - codeMax - codeMin
	finalCode := remaining / (adcCalTimes - 2)
	if remaining%(adcCalTimes-2) >= 4 {
		finalCode++
	}

	return finalCode
}

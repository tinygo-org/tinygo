//go:build py32 && py32_no_hsi_fs && !py32f410xx && !py32f403_hse12_72mhz && !py32f403_hsi_72mhz

package runtime

// PY32F403 loads the factory trim in hardware. PY32E407 startup does not
// load an additional HSI trim value.
func configureHSI() {
}

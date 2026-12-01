//go:build py32f403xx && py32f403_hsi_72mhz

package runtime

import "device/py32"

// Puya LL_RCC_PLLSOURCE_HSI_DIV1 selects the undivided 8MHz HSI input.
const py32F403PLLConfig = 7 << py32.RCC_CFGR_PLLMULL_L_Pos

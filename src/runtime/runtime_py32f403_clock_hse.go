//go:build py32f403xx && py32f403_hse12_72mhz

package runtime

import "device/py32"

const py32F403PLLConfig = py32.RCC_CFGR_PLLSRC | 4<<py32.RCC_CFGR_PLLMULL_L_Pos

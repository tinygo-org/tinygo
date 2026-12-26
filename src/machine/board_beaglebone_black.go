//go:build beaglebone_black

package machine

// The blue user LEDs. am335x-bone-common.dtsi in Linux, leds node.
const (
	LED          = LED_USR0
	LED_USR0 Pin = 32 + 21
	LED_USR1 Pin = 32 + 22
	LED_USR2 Pin = 32 + 23
	LED_USR3 Pin = 32 + 24
)

// Header P8. The eMMC uses P8_03 to P8_06 and P8_20 to P8_25, and HDMI uses
// P8_27 to P8_46. gpio-line-names in Linux am335x-boneblack.dts.
const (
	P8_03 Pin = 32 + 6
	P8_04 Pin = 32 + 7
	P8_05 Pin = 32 + 2
	P8_06 Pin = 32 + 3
	P8_07 Pin = 64 + 2
	P8_08 Pin = 64 + 3
	P8_09 Pin = 64 + 5
	P8_10 Pin = 64 + 4
	P8_11 Pin = 32 + 13
	P8_12 Pin = 32 + 12
	P8_13 Pin = 0 + 23
	P8_14 Pin = 0 + 26
	P8_15 Pin = 32 + 15
	P8_16 Pin = 32 + 14
	P8_17 Pin = 0 + 27
	P8_18 Pin = 64 + 1
	P8_19 Pin = 0 + 22
	P8_20 Pin = 32 + 31
	P8_21 Pin = 32 + 30
	P8_22 Pin = 32 + 5
	P8_23 Pin = 32 + 4
	P8_24 Pin = 32 + 1
	P8_25 Pin = 32 + 0
	P8_26 Pin = 32 + 29
	P8_27 Pin = 64 + 22
	P8_28 Pin = 64 + 24
	P8_29 Pin = 64 + 23
	P8_30 Pin = 64 + 25
	P8_31 Pin = 0 + 10
	P8_32 Pin = 0 + 11
	P8_33 Pin = 0 + 9
	P8_34 Pin = 64 + 17
	P8_35 Pin = 0 + 8
	P8_36 Pin = 64 + 16
	P8_37 Pin = 64 + 14
	P8_38 Pin = 64 + 15
	P8_39 Pin = 64 + 12
	P8_40 Pin = 64 + 13
	P8_41 Pin = 64 + 10
	P8_42 Pin = 64 + 11
	P8_43 Pin = 64 + 8
	P8_44 Pin = 64 + 9
	P8_45 Pin = 64 + 6
	P8_46 Pin = 64 + 7
)

// Header P9. P9_15, P9_41 and P9_42 also connect to GPIO2_0, GPIO3_20 and
// GPIO3_18, which must stay inputs.
const (
	P9_11 Pin = 0 + 30
	P9_12 Pin = 32 + 28
	P9_13 Pin = 0 + 31
	P9_14 Pin = 32 + 18
	P9_15 Pin = 32 + 16
	P9_16 Pin = 32 + 19
	P9_17 Pin = 0 + 5
	P9_18 Pin = 0 + 4
	P9_19 Pin = 0 + 13
	P9_20 Pin = 0 + 12
	P9_21 Pin = 0 + 3
	P9_22 Pin = 0 + 2
	P9_23 Pin = 32 + 17
	P9_24 Pin = 0 + 15
	P9_25 Pin = 96 + 21
	P9_26 Pin = 0 + 14
	P9_27 Pin = 96 + 19
	P9_28 Pin = 96 + 17
	P9_29 Pin = 96 + 15
	P9_30 Pin = 96 + 16
	P9_31 Pin = 96 + 14
	P9_41 Pin = 0 + 20
	P9_42 Pin = 0 + 7
)

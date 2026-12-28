//go:build ch32v003

// Package ch32 has the registers of the WCH CH32V003.
//
// Names and offsets are from https://github.com/ch32-rs/ch32-data
package ch32

import (
	"runtime/volatile"
	"unsafe"
)

const Device = "CH32V003"

const (
	IRQ_NMI       = 2
	IRQ_HardFault = 3
	IRQ_SysTick   = 12
)

type FLASH_Type struct {
	ACTLR volatile.Register32 // 0x00
}

type RCC_Type struct {
	CTLR      volatile.Register32 // 0x00
	CFGR0     volatile.Register32 // 0x04
	INTR      volatile.Register32 // 0x08
	APB2PRSTR volatile.Register32 // 0x0c
	APB1PRSTR volatile.Register32 // 0x10
	AHBPCENR  volatile.Register32 // 0x14
	APB2PCENR volatile.Register32 // 0x18
	APB1PCENR volatile.Register32 // 0x1c
	_         [4]byte
	RSTSCKR   volatile.Register32 // 0x24
}

type GPIO_Type struct {
	CFGLR volatile.Register32 // 0x00
	_     [4]byte
	INDR  volatile.Register32 // 0x08
	OUTDR volatile.Register32 // 0x0c
	BSHR  volatile.Register32 // 0x10
	BCR   volatile.Register32 // 0x14
	LCKR  volatile.Register32 // 0x18
}

type SYSTICK_Type struct {
	CTLR volatile.Register32 // 0x00
	SR   volatile.Register32 // 0x04
	CNT  volatile.Register32 // 0x08
	_    [4]byte
	CMP  volatile.Register32 // 0x10
}

type PFIC_Type struct {
	_    [0x100]byte
	IENR [2]volatile.Register32 // 0x100
}

var (
	GPIOA   = (*GPIO_Type)(unsafe.Pointer(uintptr(0x40010800)))
	GPIOC   = (*GPIO_Type)(unsafe.Pointer(uintptr(0x40011000)))
	GPIOD   = (*GPIO_Type)(unsafe.Pointer(uintptr(0x40011400)))
	RCC     = (*RCC_Type)(unsafe.Pointer(uintptr(0x40021000)))
	FLASH   = (*FLASH_Type)(unsafe.Pointer(uintptr(0x40022000)))
	PFIC    = (*PFIC_Type)(unsafe.Pointer(uintptr(0xe000e000)))
	SYSTICK = (*SYSTICK_Type)(unsafe.Pointer(uintptr(0xe000f000)))
)

const (
	FLASH_ACTLR_LATENCY = 1 << 0

	RCC_CTLR_PLLON  = 1 << 24
	RCC_CTLR_PLLRDY = 1 << 25

	RCC_CFGR0_SW_PLL   = 0b10 << 0
	RCC_CFGR0_SWS_Msk  = 0b11 << 2
	RCC_CFGR0_SWS_PLL  = 0b10 << 2
	RCC_CFGR0_HPRE_Msk = 0b1111 << 4

	RCC_APB2PCENR_AFIOEN = 1 << 0
	RCC_APB2PCENR_IOPAEN = 1 << 2
	RCC_APB2PCENR_IOPCEN = 1 << 4
	RCC_APB2PCENR_IOPDEN = 1 << 5

	SYSTICK_CTLR_STE   = 1 << 0
	SYSTICK_CTLR_STIE  = 1 << 1
	SYSTICK_CTLR_STCLK = 1 << 2
	SYSTICK_SR_CNTIF   = 1 << 0
)

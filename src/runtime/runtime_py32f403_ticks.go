//go:build py32f403xx && py32f403_highres

package runtime

import (
	"device/arm"
	"device/py32"
	"machine"
	"runtime/interrupt"
	"runtime/volatile"
)

// TIM2 is reserved by this opt-in runtime. Unlike some STM32 parts, F403 TIM2
// is 16-bit (RM chapter 14), so extend its 65.536ms overflows in software.
var py32TimerOverflows volatile.Register64

// Replace shared SysTick only for the opt-in timing profile.
// PY32F403 RM chapter 14 specifies a 16-bit TIM2.
func initSysTick() {
	if machine.CPUFrequency() != 72_000_000 ||
		py32.RCC.CFGR.Get()&(py32.RCC_CFGR_HPRE_Msk|py32.RCC_CFGR_PPRE1_Msk) != 0 {
		panic("PY32F403: high-resolution timer requires 72MHz HCLK/APB1")
	}
	arm.SYST.SYST_CSR.Set(0)
	arm.SCB.ICSR.Set(arm.SCB_ICSR_PENDSTCLR)

	py32.RCC.APB1ENR.SetBits(py32.RCC_APB1ENR_TIM2EN)
	py32.RCC.APB1RSTR.SetBits(py32.RCC_APB1RSTR_TIM2RST)
	py32.RCC.APB1RSTR.ClearBits(py32.RCC_APB1RSTR_TIM2RST)
	py32.TIM2.CR1.Set(0)
	py32.TIM2.DIER.Set(0)
	py32.TIM2.PSC.Set(71) // 72MHz / (71+1) = 1MHz
	py32.TIM2.ARR.Set(0xffff)
	py32.TIM2.CNT.Set(0)
	py32.TIM2.EGR.Set(py32.TIM_EGR_UG) // load the buffered prescaler
	py32.TIM2.SR.Set(0)
	py32TimerOverflows.Set(0)
	py32.TIM2.DIER.Set(py32.TIM_DIER_UIE)
	irq := interrupt.New(py32.IRQ_TIM2, py32HandleTimerOverflow)
	irq.SetPriority(0x40) // can preempt USB callbacks
	irq.Enable()
	py32.TIM2.CR1.Set(py32.TIM_CR1_CEN)
}

func waitForEvents() {
	arm.Asm("wfe")
}

func py32HandleTimerOverflow(interrupt.Interrupt) {
	if py32.TIM2.SR.HasBits(py32.TIM_SR_UIF) {
		py32.TIM2.SR.Set(0)
		py32TimerOverflows.Set(py32TimerOverflows.Get() + 1)
	}
}

func ticksToNanoseconds(value timeUnit) int64 {
	return int64(value) * 1000
}

func nanosecondsToTicks(ns int64) timeUnit {
	// Round positive sleeps up: a sub-microsecond delay must not become zero.
	value := ns / 1000
	if ns%1000 > 0 {
		value++
	}
	return timeUnit(value)
}

//go:linkname ticks runtime.ticks
func ticks() timeUnit {
	mask := interrupt.Disable()
	overflows := py32TimerOverflows.Get()
	counter := py32.TIM2.CNT.Get()
	if py32.TIM2.SR.HasBits(py32.TIM_SR_UIF) {
		// Count an overflow whose ISR has not run, and re-read after the wrap.
		// Do not clear UIF: the ISR must still commit this overflow.
		overflows++
		counter = py32.TIM2.CNT.Get()
	}
	interrupt.Restore(mask)
	return timeUnit(overflows<<16 | uint64(counter))
}

func sleepTicks(d timeUnit) {
	if d <= 0 {
		return
	}
	// Keep interrupts enabled and add one tick for the truncated start fraction.
	// WFE would delay short sleeps until the next timer overflow.
	stop := ticks() + d + 1
	for ticks() < stop {
	}
}

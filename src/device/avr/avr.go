package avr

import "C"

// Run the given assembly code. The code will be marked as having side effects,
// as it doesn't produce output and thus would normally be eliminated by the
// optimizer.
func Asm(asm string)

// Run the given inline assembly. The code will be marked as having side
// effects, as it would otherwise be optimized away. The inline assembly string
// recognizes template values in the form {name}, like so:
//
//	avr.AsmFull(
//	    "str {value}, {result}",
//	    map[string]interface{}{
//	        "value":  1
//	        "result": &dest,
//	    })
//
// You can use {} in the asm string (which expands to a register) to set the
// return value.
func AsmFull(asm string, regs map[string]interface{}) uintptr

// DisableInterrupts disables all interrupts, and returns the old SREG.
//
//export DisableInterrupts
func DisableInterrupts() uint8

// EnableInterrupts restores SREG to the value returned by DisableInterrupts.
//
//export EnableInterrupts
func EnableInterrupts(sreg uint8)

// CLI disables interrupts.
//
//export tinygo_avr_cli
func CLI()

// SEI enables interrupts.
//
//export tinygo_avr_sei
func SEI()

// Sleep executes the sleep instruction.
//
//export tinygo_avr_sleep
func Sleep()

// SEISleep enables interrupts and sleeps. No interrupt can occur between the
// two instructions.
//
//export tinygo_avr_sei_sleep
func SEISleep()

// SEISleepCLI enables interrupts, sleeps, and disables interrupts again after
// the wakeup interrupt.
//
//export tinygo_avr_sei_sleep_cli
func SEISleepCLI()

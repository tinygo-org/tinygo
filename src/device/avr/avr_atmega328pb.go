//go:build avr && atmega328pb

package avr

// The atmega328pb has two TWI units, so its first one is TWBR0, TWSR0 and so on.
var (
	TWBR = TWBR0
	TWSR = TWSR0
	TWCR = TWCR0
	TWDR = TWDR0
)

const (
	TWSR_TWPS0 = TWSR0_TWPS0
	TWSR_TWPS1 = TWSR0_TWPS1
	TWCR_TWEN  = TWCR0_TWEN
	TWCR_TWINT = TWCR0_TWINT
	TWCR_TWSTO = TWCR0_TWSTO
	TWCR_TWEA  = TWCR0_TWEA
	TWCR_TWSTA = TWCR0_TWSTA
)

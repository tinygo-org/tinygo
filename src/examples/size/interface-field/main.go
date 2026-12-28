package main

// The types in this program have a field with an interface type, as a driver has for its bus.
// See https://github.com/tinygo-org/tinygo/issues/7593.

type bus interface {
	Tx(w, r []byte) error
}

type sensor interface {
	Read() (int16, error)
}

type hardwareBus struct{ count uint8 }

func (b *hardwareBus) Tx(w, r []byte) error {
	b.count++
	for i := range r {
		r[i] = b.count
	}
	return nil
}

type softwareBus struct{ level uint8 }

func (b *softwareBus) Tx(w, r []byte) error {
	for i := range r {
		b.level ^= w[0]
		r[i] = b.level
	}
	return nil
}

type thermometer struct {
	bus bus
	buf [2]byte
}

func (t *thermometer) Read() (int16, error) {
	err := t.bus.Tx([]byte{0x05}, t.buf[:])
	return int16(t.buf[0])<<8 | int16(t.buf[1]), err
}

type barometer struct {
	bus bus
	buf [1]byte
}

func (b *barometer) Read() (int16, error) {
	err := b.bus.Tx([]byte{0xF7}, b.buf[:])
	return int16(b.buf[0]), err
}

var sensors = [...]sensor{
	&thermometer{bus: &hardwareBus{}},
	&barometer{bus: &softwareBus{}},
}

func main() {
	for _, s := range sensors {
		v, err := s.Read()
		println(v, err == nil)
	}
}

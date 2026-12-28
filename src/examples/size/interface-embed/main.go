package main

// The wrappers in this program embed an interface, as the type that sort.Reverse returns does.
// See https://github.com/tinygo-org/tinygo/issues/7593.

type display interface {
	Size() (x, y int16)
	SetPixel(x, y int16, on bool)
	Display() error
}

type panel struct{ frame [32]byte }

func (p *panel) Size() (x, y int16) { return 16, 16 }

func (p *panel) SetPixel(x, y int16, on bool) {
	i, mask := y*2+x/8, byte(1)<<(x%8)
	if on {
		p.frame[i] |= mask
	} else {
		p.frame[i] &^= mask
	}
}

func (p *panel) Display() error {
	var sum byte
	for _, b := range p.frame {
		sum += b
	}
	println(sum)
	return nil
}

type rotated struct{ display }

func (r rotated) SetPixel(x, y int16, on bool) {
	w, h := r.display.Size()
	r.display.SetPixel(w-1-x, h-1-y, on)
}

type inverted struct{ display }

func (i inverted) SetPixel(x, y int16, on bool) { i.display.SetPixel(x, y, !on) }

func line(d display) {
	w, _ := d.Size()
	for x := range w {
		d.SetPixel(x, x, true)
	}
	d.Display()
}

func main() {
	p := &panel{}
	for _, d := range [...]display{p, rotated{p}, inverted{p}} {
		line(d)
	}
}

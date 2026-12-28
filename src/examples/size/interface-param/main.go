package main

// The function type in this program has a parameter with an interface type, as http.HandlerFunc has.
// See https://github.com/tinygo-org/tinygo/issues/7593.

type writer interface {
	WriteString(s string) (int, error)
	WriteByte(c byte) error
}

type handler interface {
	Serve(w writer, arg byte)
}

type handlerFunc func(w writer, arg byte)

func (f handlerFunc) Serve(w writer, arg byte) { f(w, arg) }

type console struct{ line []byte }

func (c *console) WriteString(s string) (int, error) {
	c.line = append(c.line, s...)
	return len(s), nil
}

func (c *console) WriteByte(b byte) error {
	c.line = append(c.line, b)
	return nil
}

type counter struct{ n byte }

func (c *counter) Serve(w writer, arg byte) {
	c.n += arg
	w.WriteString("count ")
	w.WriteByte('0' + c.n)
}

var handlers = [...]handler{
	&counter{},
	handlerFunc(func(w writer, arg byte) {
		w.WriteString("level ")
		w.WriteByte('a' + arg)
	}),
}

func main() {
	for i, h := range handlers {
		c := &console{}
		h.Serve(c, byte(i+1))
		println(string(c.line))
	}
}

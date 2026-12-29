package rand_test

import (
	"crypto/rand"
	"errors"
	"io"
	"testing"
	"testing/iotest"
)

func TestTextReadError(t *testing.T) {
	defer func(r io.Reader) { rand.Reader = r }(rand.Reader)
	rand.Reader = iotest.ErrReader(errors.New("test failure"))
	defer func() {
		const want = "crypto/rand: failed to read random data: test failure"
		if got := recover(); got != want {
			t.Errorf("recover() = %v, want %q", got, want)
		}
	}()
	rand.Text()
}

package main

import (
	"flag"
	"io"
	"os"
	"strings"
	"testing"
)

func TestParent(t *testing.T) {
	t.Run("parallel", func(t *testing.T) {
		t.Parallel()
	})
}

func TestFiltered(t *testing.T) {
	t.Error("-test.run did not filter this test")
}

type matchString func(pattern, name string) (bool, error)

func (f matchString) MatchString(pattern, name string) (bool, error) {
	return f(pattern, name)
}

func (f matchString) StartCPUProfile(w io.Writer) error           { return nil }
func (f matchString) StopCPUProfile()                             {}
func (f matchString) WriteProfileTo(string, io.Writer, int) error { return nil }

func main() {
	if testing.Testing() {
		println("testing.Testing() returned true outside a test binary")
	}
	testing.Init()
	flag.Set("test.v", "true")
	flag.Set("test.parallel", "1")
	flag.Set("test.run", "TestParent")
	m := testing.MainStart(
		matchString(func(pattern, name string) (bool, error) {
			return strings.Contains(name, pattern), nil
		}),
		[]testing.InternalTest{
			{Name: "TestParent", F: TestParent},
			{Name: "TestFiltered", F: TestFiltered},
		},
		nil,
		nil,
		nil,
	)
	os.Exit(m.Run())
}

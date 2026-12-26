package main

import (
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/tinygo-org/tinygo/goenv"
)

func TestDocCandidates(t *testing.T) {
	tests := []struct {
		args []string
		want []docCandidate
	}{
		{nil, []docCandidate{{".", ""}}},
		{[]string{"machine"}, []docCandidate{{"machine", ""}, {".", "machine"}}},
		{[]string{"machine.I2C.Configure"}, []docCandidate{
			{"machine.I2C.Configure", ""},
			{"machine.I2C", "Configure"},
			{"machine", "I2C.Configure"},
			{".", "machine.I2C.Configure"},
		}},
		{[]string{"tinygo.org/x/drivers/ws2812.New"}, []docCandidate{
			{"tinygo.org/x/drivers/ws2812.New", ""},
			{"tinygo.org/x/drivers/ws2812", "New"},
		}},
		{[]string{"./ws2812"}, []docCandidate{{"./ws2812", ""}}},
		{[]string{"."}, []docCandidate{{".", ""}}},
		{[]string{"machine", "I2C0"}, []docCandidate{{"machine", "I2C0"}}},
	}
	for _, tc := range tests {
		got, err := docCandidates(tc.args)
		if err != nil {
			t.Errorf("%q: %v", tc.args, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: got %v, want %v", tc.args, got, tc.want)
		}
	}
	if _, err := docCandidates([]string{"a", "b", "c"}); err == nil {
		t.Error("expected an error for three arguments")
	}
}

func TestDocCommand(t *testing.T) {
	tests := []struct {
		args    []string
		fail    bool
		want    []string
		notWant []string
	}{
		{args: []string{"-target=pico", "machine.I2C0"}, want: []string{"package machine", "I2C0 = &_I2C0"}},
		{args: []string{"-target=pico", "machine.LED"}, want: []string{"LED Pin = GPIO25"}},
		{args: []string{"-target=pico", "machine.I2C.Configure"}, want: []string{"func (i2c *I2C) Configure(config I2CConfig) error"}},
		{args: []string{"-target=pico", "machine", "I2C.Configure"}, want: []string{"func (i2c *I2C) Configure(config I2CConfig) error"}},
		{args: []string{"-target=pico", "-short", "machine"}, want: []string{"var I2C0 = &_I2C0"}, notWant: []string{"package machine"}},
		{args: []string{"-target=wasip1", "-short", "machine"}, notWant: []string{"I2C0"}},
		{args: []string{"-target=pico", "machine.NoSuchSymbol"}, fail: true, want: []string{"no symbol NoSuchSymbol in package machine"}},
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(os.Args[0], append([]string{"test-main", "doc"}, tc.args...)...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "TINYGOROOT="+goenv.Get("TINYGOROOT"), "GOFLAGS=")
			out, err := cmd.CombinedOutput()
			if (err != nil) != tc.fail {
				t.Fatalf("err = %v, output:\n%s", err, out)
			}
			for _, s := range tc.want {
				if !strings.Contains(string(out), s) {
					t.Errorf("output does not contain %q:\n%s", s, out)
				}
			}
			for _, s := range tc.notWant {
				if strings.Contains(string(out), s) {
					t.Errorf("output contains %q:\n%s", s, out)
				}
			}
		})
	}
}

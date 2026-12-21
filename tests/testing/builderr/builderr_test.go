//go:build tinygo

package builderr_test

import (
	"testing"

	"github.com/tinygo-org/tinygo/tests/testing/builderr"
)

func TestThing(t *testing.T) {
	builderr.Thing()
}

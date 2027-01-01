package main

// Tests of the Go language that do not run on AVR.

import (
	"github.com/tinygo-org/tinygo/testdata/languagelarge/aggregatestorage"
	"github.com/tinygo-org/tinygo/testdata/languagelarge/closurecapture"
	"github.com/tinygo-org/tinygo/testdata/languagelarge/localtypes"
	"github.com/tinygo-org/tinygo/testdata/languagelarge/mapbigkey"
	"github.com/tinygo-org/tinygo/testdata/languagelarge/slicebounds"
	"github.com/tinygo-org/tinygo/testdata/languagelarge/testing"
)

func main() {
	testing.Main([]testing.Test{
		{"aggregatestorage", aggregatestorage.Test},
		{"closurecapture", closurecapture.Test},
		{"localtypes", localtypes.Test},
		{"mapbigkey", mapbigkey.Test},
		{"slicebounds", slicebounds.Test},
	})
}

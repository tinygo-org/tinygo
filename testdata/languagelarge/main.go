package main

// Tests of the Go language that do not run on AVR.

import (
	"github.com/tinygo-org/tinygo/testdata/languagelarge/aggregatestorage"
	"github.com/tinygo-org/tinygo/testdata/languagelarge/closurecapture"
	"github.com/tinygo-org/tinygo/testdata/languagelarge/localtypes"
	"github.com/tinygo-org/tinygo/testdata/languagelarge/mapbigkey"
	"github.com/tinygo-org/tinygo/testdata/languagelarge/slicebounds"
)

func main() {
	println("# aggregatestorage")
	aggregatestorage.Test()
	println("# closurecapture")
	closurecapture.Test()
	println("# localtypes")
	localtypes.Test()
	println("# mapbigkey")
	mapbigkey.Test()
	println("# slicebounds")
	slicebounds.Test()
}

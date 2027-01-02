package lib2

import (
	"reflect"

	"github.com/tinygo-org/tinygo/testdata/localtypes/lib"
)

var IntFunction = lib.GenericFunction[int]()
var ArrayFunction = lib.GenericFunction[[4]int]()

func IntPair() (any, any, lib.Checker, lib.Checker) { return lib.GenericWithLocals[int]() }

func IntLocal() any { return lib.Generic[int]{}.Local() }

func IntClosureLocal() any { return lib.Generic[int]{}.ClosureLocal() }

func IntTypeArgLocal() reflect.Type { return lib.Generic[int]{}.TypeArgLocal() }

func StringPassedLocal() any { return lib.PassedLocal("x") }

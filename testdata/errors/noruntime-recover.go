package main

import (
	"regexp"
	"strings"
)

// These functions run at compile time only.

var outsideDeferResult = outsideDefer()

//go:noruntime
func outsideDefer() any { return recover() }

var parentFrameResult = parentFrame()

//go:noruntime
func parentFrame() int {
	value := 0
	withDefer(&value)
	return value + 1
}

func withDefer(value *int) {
	defer func() {
		if recover() == nil {
			*value = 41
		}
	}()
}

var regexpResult = validRegexp()

//go:noruntime
func validRegexp() *regexp.Regexp { return regexp.MustCompile("asdf") }

// These functions remain reachable at run time.

var recoverPanicResult = recoverPanic()

//go:noruntime
func recoverPanic() (r int) {
	defer func() {
		if recover() != nil {
			r = 1
		}
	}()
	panic("x")
}

var recoverFaultResult = recoverFault(5)

//go:noruntime
func recoverFault(i int) (r int) {
	defer func() {
		if recover() != nil {
			r = 1
		}
	}()
	var a [2]int
	return a[i]
}

var invalidRegexpResult = invalidRegexp()

//go:noruntime
func invalidRegexp() *regexp.Regexp { return regexp.MustCompile("(") }

var nestedRegexpResult = nestedRegexp()

//go:noruntime
func nestedRegexp() error {
	_, err := regexp.Compile(strings.Repeat("(", 1001) + strings.Repeat(")", 1001))
	return err
}

func main() {
	println(outsideDeferResult == nil, parentFrameResult, regexpResult.MatchString("asdf"))
	println(recoverPanicResult, recoverFaultResult, invalidRegexpResult != nil, nestedRegexpResult != nil)
}

// ERROR: {{.*}}runtime.go:{{[0-9]+}}: //go:noruntime function main.recoverPanic is used at runtime by runtime.initAll
// ERROR: {{.*}}runtime.go:{{[0-9]+}}: //go:noruntime function main.recoverFault is used at runtime by runtime.initAll
// ERROR: {{.*}}runtime.go:{{[0-9]+}}: //go:noruntime function main.invalidRegexp is used at runtime by runtime.initAll
// ERROR: {{.*}}runtime.go:{{[0-9]+}}: //go:noruntime function main.nestedRegexp is used at runtime by runtime.initAll
// ERROR: noruntime-recover.go:42: //go:noruntime function main.recoverPanic remains reachable at runtime
// ERROR: noruntime-recover.go:54: //go:noruntime function main.recoverFault remains reachable at runtime
// ERROR: noruntime-recover.go:67: //go:noruntime function main.invalidRegexp remains reachable at runtime
// ERROR: noruntime-recover.go:72: //go:noruntime function main.nestedRegexp remains reachable at runtime

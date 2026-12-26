package main

import (
	"runtime/volatile"
	_ "unsafe"
)

type number int

type calculator interface{ calc() int }

type observer interface{ other() int }

type large [100]int

// These functions run at compile time only.

var evaluatedResult = evaluated(12)

//go:noruntime
func evaluated(n int) int { return n * 7 }

var belowLimitResult = belowLimit(4095)

//go:noruntime
func belowLimit(n int) int {
	sum := 0
	for i := 0; i < n; i++ {
		sum += i
	}
	return sum
}

//go:linkname evaluatedAlias main.evaluatedLinkname
func evaluatedAlias(n int) int

var evaluatedAliasResult = evaluatedAlias(12)

//go:noruntime
func evaluatedLinkname(n int) int { return n * 7 }

//go:linkname unusedAlias main.unusedLinkname
func unusedAlias(n int) int

//go:noruntime
func unusedLinkname(n int) int { return n * 7 }

//go:noruntime
func unused(n int) int { return n * 7 }

//go:noruntime
func calledByDead(n int) int { return n * 7 }

func dead() int { return calledByDead(12) }

var evaluatedValueResult = func() int { f := evaluatedValue; return f(12) }()

//go:noruntime
func evaluatedValue(n int) int { return n * 7 }

var unusedCallback = unusedValue

//go:noruntime
func unusedValue(n int) int { return n * 7 }

var aggregateResult = aggregate(large{12})

//go:noruntime
func aggregate(n large) int { return n[0] * 7 }

var genericResult = generic(12)

//go:noruntime
func generic[T ~int](n T) T { return n * 7 }

// These functions remain reachable at run time.

var loopLimitResult = loopLimit(4097)

//go:noruntime
func loopLimit(n int) int {
	sum := 0
	for i := 0; i < n; i++ {
		sum += i
	}
	return sum
}

//go:noruntime
func called(n int) int { return n * 7 }

//go:inline
//go:noruntime
func inlineHint(n int) int { return n * 7 }

//go:linkname aliasBefore main.linknameBefore
func aliasBefore(n int) int

//go:noruntime
func linknameBefore(n int) int { return n * 7 }

//go:noruntime
func linknameAfter(n int) int { return n * 7 }

//go:linkname aliasAfter main.linknameAfter
func aliasAfter(n int) int

var callback = functionValue

//go:noruntime
func functionValue(n int) int { return n * 7 }

var register volatile.Register32

var unsupportedResult = unsupported()

//go:noruntime
func unsupported() uint32 { return register.Get() }

//go:noruntime
func genericRuntime[T ~int](n T) T { return n * 7 }

var methodCallback = number(12).methodValue

//go:noruntime
func (n number) methodValue() int { return int(n) * 7 }

var interfaceValue calculator = number(12)

//go:noruntime
func (n number) calc() int { return int(n) * 7 }

//go:export exported
//go:noruntime
func exported(n int) int { return n * 7 }

type retained int

var retainedValue observer = retained(12)

//go:noruntime
func (n retained) calc() int { return int(n) * 7 }

func (n retained) other() int { return int(n) }

//go:wasmimport env ext
func ext() int32

var a, b, c, d int32

func init() { partialStore() }

//go:noruntime
func partialStore() { a = 5; b = ext() }

func init() { partialStoreNested() }

//go:noruntime
func partialStoreNested() { c = 5; d = helper() }

func helper() int32 { return ext() }

func main() {
	println(evaluatedResult, belowLimitResult, evaluatedAliasResult, evaluatedValueResult, aggregateResult, genericResult)
	println(loopLimitResult)
	println(called(12))
	println(inlineHint(12))
	println(aliasBefore(12))
	println(aliasAfter(12))
	println(callback(12))
	println(unsupportedResult)
	println(genericRuntime(12))
	println(methodCallback())
	println(interfaceValue.calc())
	println(retainedValue.other())
	println(a, b, c, d)
}

// ERROR: {{.*}}runtime.go:{{[0-9]+}}: //go:noruntime function main.loopLimit is used at runtime by runtime.initAll
// ERROR: {{.*}}runtime.go:{{[0-9]+}}: //go:noruntime function main.unsupported is used at runtime by runtime.initAll
// ERROR: {{.*}}runtime.go:{{[0-9]+}}: //go:noruntime function main.partialStore is used at runtime by runtime.initAll
// ERROR: {{.*}}runtime.go:{{[0-9]+}}: //go:noruntime function main.partialStoreNested is used at runtime by runtime.initAll
// ERROR: noruntime-reachable.go:81: //go:noruntime function main.loopLimit remains reachable at runtime
// ERROR: noruntime-reachable.go:90: //go:noruntime function main.called remains reachable at runtime
// ERROR: noruntime-reachable.go:94: //go:noruntime function main.inlineHint remains reachable at runtime
// ERROR: noruntime-reachable.go:100: //go:noruntime function main.linknameBefore remains reachable at runtime
// ERROR: noruntime-reachable.go:103: //go:noruntime function main.linknameAfter remains reachable at runtime
// ERROR: noruntime-reachable.go:111: //go:noruntime function main.functionValue remains reachable at runtime
// ERROR: noruntime-reachable.go:118: //go:noruntime function main.unsupported remains reachable at runtime
// ERROR: noruntime-reachable.go:121: //go:noruntime function main.genericRuntime[basic:int] remains reachable at runtime
// ERROR: noruntime-reachable.go:126: //go:noruntime function (main.number).methodValue remains reachable at runtime
// ERROR: noruntime-reachable.go:126:17: //go:noruntime function (main.number).methodValue is used at runtime by (main.number).methodValue$invoke
// ERROR: noruntime-reachable.go:131: //go:noruntime function (main.number).calc remains reachable at runtime
// ERROR: noruntime-reachable.go:131:17: //go:noruntime function (main.number).calc is used at runtime by (main.number).calc$invoke
// ERROR: noruntime-reachable.go:135: //go:noruntime function exported remains reachable at runtime
// ERROR: noruntime-reachable.go:142: //go:noruntime function (main.retained).calc remains reachable at runtime
// ERROR: noruntime-reachable.go:142:19: //go:noruntime function (main.retained).calc is used at runtime by (main.retained).calc$invoke
// ERROR: noruntime-reachable.go:154: //go:noruntime function main.partialStore remains reachable at runtime
// ERROR: noruntime-reachable.go:159: //go:noruntime function main.partialStoreNested remains reachable at runtime
// ERROR: noruntime-reachable.go:166:16: //go:noruntime function main.called is used at runtime by main.main
// ERROR: noruntime-reachable.go:167:20: //go:noruntime function main.inlineHint is used at runtime by main.main
// ERROR: noruntime-reachable.go:168:21: //go:noruntime function main.linknameBefore is used at runtime by main.main
// ERROR: noruntime-reachable.go:169:20: //go:noruntime function main.linknameAfter is used at runtime by main.main
// ERROR: noruntime-reachable.go:170:10: //go:noruntime function main.functionValue is used at runtime by main.main
// ERROR: noruntime-reachable.go:172:24: //go:noruntime function main.genericRuntime[basic:int] is used at runtime by main.main

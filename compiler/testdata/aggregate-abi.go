package main

type aggregateValue [600]int32

type directAggregate [64]int32

type overLimitAggregate [65]int32

type budgetAggregate [63]int32

type smallBudgetAggregate [55]int32

// On a target with a large stack, aggregates over 16 values that fit in
// MaxStackAlloc are passed by pointer.
type largeStackDirectAggregate [16]int32

type largeStackSplitAggregate [17]int32

type interfaceBoundaryAggregate [998]int32

//go:noinline
func readDirectAggregates(x, y directAggregate) int32 {
	return x[0] + y[len(y)-1]
}

//go:noinline
func readLargeStackAggregates(x largeStackDirectAggregate, y largeStackSplitAggregate) int32 {
	return x[0] + y[0]
}

//go:noinline
func readLimitAggregates(x, y directAggregate) (int32, int32) {
	return x[0], y[0]
}

//go:noinline
func readBoundaryAggregates(a0, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15 budgetAggregate) int32 {
	return a0[0] + a15[len(a15)-1]
}

//go:noinline
func readAggregates(x, y aggregateValue) int32 {
	return x[0] + y[len(y)-1]
}

//go:noinline
func readSingleAggregate(value aggregateValue) int32 {
	return value[0]
}

//go:noinline
func readThreeAggregates(x, y, z overLimitAggregate) int32 {
	return x[0] + y[0] + z[0]
}

//go:noinline
func readResultBudget(a0, a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15, a16 smallBudgetAggregate, y directAggregate) (int32, int32) {
	return a0[0], y[0]
}

func selectAggregate(cond bool, x, y aggregateValue) int32 {
	selected := x
	if cond {
		selected = y
	}
	return readSingleAggregate(selected)
}

func callAggregates(x, y aggregateValue) int32 {
	return readAggregates(x, y)
}

func callAggregateFunction(fn func(aggregateValue, aggregateValue) int32, x, y aggregateValue) int32 {
	return fn(x, y)
}

type aggregateReceiver struct{}

type aggregateInterface interface {
	read(aggregateValue, aggregateValue) int32
}

type boundaryInterface interface {
	readBoundary(interfaceBoundaryAggregate) int32
}

//go:noinline
func (aggregateReceiver) read(x, y aggregateValue) int32 {
	return x[0] + y[len(y)-1]
}

func callAggregateMethod(receiver aggregateReceiver, x, y aggregateValue) int32 {
	return receiver.read(x, y)
}

func callBoundAggregateMethod(receiver aggregateReceiver, x, y aggregateValue) int32 {
	method := receiver.read
	return method(x, y)
}

func callAggregateInterface(receiver aggregateInterface, x, y aggregateValue) int32 {
	return receiver.read(x, y)
}

func (aggregateReceiver) readBoundary(value interfaceBoundaryAggregate) int32 {
	return value[0]
}

func callBoundaryInterface(receiver boundaryInterface, value interfaceBoundaryAggregate) int32 {
	return receiver.readBoundary(value)
}

func deferAggregates(x, y aggregateValue) {
	defer readAggregates(x, y)
}

func deferAggregateFunction(fn func(aggregateValue, aggregateValue) int32, x, y aggregateValue) {
	defer fn(x, y)
}

func goAggregates(x, y aggregateValue) {
	go readAggregates(x, y)
}

func goAggregateFunction(fn func(aggregateValue, aggregateValue) int32, x, y aggregateValue) {
	go fn(x, y)
}

//export readAggregateExport
func readAggregateExport(value aggregateValue) int32 {
	return value[0]
}

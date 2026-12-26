package reflect_test

import (
	"reflect"
	"testing"
)

type methodTarget int

func (v methodTarget) Keep() int  { return int(v) + 1 }
func (v methodTarget) Other() int { return int(v) + 2 }

type methodNumber int

func (methodNumber) String() string { return "number" }

type methodFunction func() int

func (methodFunction) String() string { return "function" }

// These variables test method lookups during package initialization.
var (
	lookupValueMethod  = reflect.Value.MethodByName
	lookupTypeMethod   = reflect.Type.MethodByName
	indexValueMethod   = reflect.Value.Method
	boundMethodLookup  = reflect.ValueOf(methodTarget(41)).MethodByName
	iterateValueMethod = reflect.Value.Methods

	numberMethod   = reflect.ValueOf(methodNumber(23)).Method(0)
	functionMethod = reflect.ValueOf(methodFunction(nil)).Method(0)
)

func TestInitializedMethodValue(t *testing.T) {
	if got := numberMethod.Call(nil)[0].String(); got != "number" {
		t.Errorf("number method returned %q, want %q", got, "number")
	}
	if got := functionMethod.Call(nil)[0].String(); got != "function" {
		t.Errorf("function method returned %q, want %q", got, "function")
	}
}

func TestInitializedMethodLookup(t *testing.T) {
	value := reflect.ValueOf(methodTarget(41))
	if got := lookupValueMethod(value, "Keep").Call(nil)[0].Int(); got != 42 {
		t.Errorf("Value.MethodByName: Keep returned %d, want 42", got)
	}
	if method, ok := lookupTypeMethod(value.Type(), "Other"); !ok {
		t.Error("Type.MethodByName: Other was not found")
	} else if got := method.Func.Call([]reflect.Value{value})[0].Int(); got != 43 {
		t.Errorf("Type.MethodByName: Other returned %d, want 43", got)
	}
	if got := indexValueMethod(value, 1).Call(nil)[0].Int(); got != 43 {
		t.Errorf("Value.Method: Other returned %d, want 43", got)
	}
	if got := boundMethodLookup("Keep").Call(nil)[0].Int(); got != 42 {
		t.Errorf("bound MethodByName: Keep returned %d, want 42", got)
	}
	count := 0
	for metadata, method := range iterateValueMethod(value) {
		if got, want := method.Call(nil)[0].Int(), int64(42+metadata.Index); got != want {
			t.Errorf("Value.Methods: %s returned %d, want %d", metadata.Name, got, want)
		}
		count++
	}
	if count != 2 {
		t.Errorf("Value.Methods returned %d methods, want 2", count)
	}
}

type aggregateReceiver [200]byte
type aggregateArgument [800]byte

func (r aggregateReceiver) Sum(a aggregateArgument) byte {
	return r[199] + a[799]
}

func (r aggregateReceiver) Pair(a [2]byte) [2]byte {
	return [2]byte{r[199] + a[0], a[1]}
}

func TestAggregateMethod(t *testing.T) {
	receiver := aggregateReceiver{199: 17}
	argument := aggregateArgument{799: 25}
	v := reflect.ValueOf(receiver)
	method, ok := v.Type().MethodByName("Sum")
	if !ok {
		t.Fatal("Sum was not found")
	}
	if got := method.Func.Call([]reflect.Value{v, reflect.ValueOf(argument)})[0].Uint(); got != 42 {
		t.Errorf("Sum returned %d, want 42", got)
	}
	if got := method.Func.Interface().(func(aggregateReceiver, aggregateArgument) byte)(receiver, argument); got != 42 {
		t.Errorf("typed Sum returned %d, want 42", got)
	}

	want := [2]byte{18, 25}
	pairArg := reflect.ValueOf([1][2]byte{{1, 25}}).Index(0)
	method, ok = v.Type().MethodByName("Pair")
	if !ok {
		t.Fatal("Pair was not found")
	}
	if got := method.Func.Call([]reflect.Value{v, pairArg})[0].Interface(); got != want {
		t.Errorf("Pair returned %v, want %v", got, want)
	}
	bound := v.MethodByName("Pair")
	converted := reflect.ValueOf([]byte{1, 25}).Convert(pairArg.Type())
	if got := bound.Call([]reflect.Value{converted})[0].Interface(); got != want {
		t.Errorf("bound Pair returned %v, want %v", got, want)
	}
	if got := bound.Interface().(func([2]byte) [2]byte)([2]byte{1, 25}); got != want {
		t.Errorf("typed bound Pair returned %v, want %v", got, want)
	}
}

type interfaceReceiver interface{ Value() int }
type firstReceiver int
type secondReceiver int

func (firstReceiver) Value() int  { return 1 }
func (secondReceiver) Value() int { return 2 }

// A method of an interface value uses the receiver at the time of the call.
func TestInterfaceMethodReceiver(t *testing.T) {
	var receiver interfaceReceiver = firstReceiver(0)
	method := reflect.ValueOf(&receiver).Elem().Method(0)
	receiver = secondReceiver(0)
	if got := method.Call(nil)[0].Int(); got != 2 {
		t.Errorf("Value returned %d, want 2", got)
	}
	if got := method.Interface().(func() int)(); got != 2 {
		t.Errorf("typed Value returned %d, want 2", got)
	}
}

type methodLookup interface {
	MethodByName(string) (reflect.Method, bool)
}

type promotedLookup struct{ methodLookup }

type boundLookup struct{}

func (boundLookup) Call() int64 {
	return reflect.ValueOf(methodTarget(41)).MethodByName("Keep").Call(nil)[0].Int()
}

//go:noinline
func callBoundLookup(v interface{ Call() int64 }) int64 {
	return v.Call()
}

func TestPromotedMethodLookup(t *testing.T) {
	value := reflect.ValueOf(methodTarget(41))
	method, ok := promotedLookup{value.Type()}.MethodByName("Keep")
	if !ok {
		t.Fatal("Keep was not found")
	}
	if got := method.Func.Call([]reflect.Value{value})[0].Int(); got != 42 {
		t.Errorf("Keep returned %d, want 42", got)
	}
	if got := callBoundLookup(boundLookup{}); got != 42 {
		t.Errorf("Keep through an interface returned %d, want 42", got)
	}
}

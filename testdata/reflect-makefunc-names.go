package main

// Every method lookup on reflect.Value here uses a constant name, so only the
// types of those methods need a MakeFunc adapter. Calling the bound methods
// through native func values checks that the right adapters are kept.

import "reflect"

type counter int

func (c counter) Add(n int) int        { return int(c) + n }
func (c counter) Name() string         { return "counter" }
func (c counter) Unused(s string) bool { return s == "" }

type label string

// Same name as counter.Add, different signature.
func (l label) Add(s string) string { return string(l) + s }

type methodLookup interface {
	MethodByName(string) reflect.Value
}

func main() {
	v := reflect.ValueOf(counter(40))
	add := v.MethodByName("Add").Interface().(func(int) int)
	println("counter.Add:", add(2))
	name := v.MethodByName("Name").Interface().(func() string)
	println("counter.Name:", name())

	ladd := reflect.ValueOf(label("x")).MethodByName("Add").Interface().(func(string) string)
	println("label.Add:", ladd("y"))

	var lookup methodLookup = v
	addFn := lookup.MethodByName("Add").Interface().(func(int) int)
	println("interface lookup:", addFn(5))

	// reflect.Type returns the method function, not a bound method value.
	m, ok := reflect.TypeOf(counter(0)).MethodByName("Unused")
	println("type lookup:", ok, m.Func.Call([]reflect.Value{reflect.ValueOf(counter(0)), reflect.ValueOf("")})[0].Bool())

	println("missing:", v.MethodByName("Missing").IsValid())
}

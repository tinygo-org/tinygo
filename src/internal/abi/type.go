package abi

type Type struct {
	// Intentionally left empty. TinyGo uses a different way to represent types,
	// so this is unimplementable. The type definition here is purely for
	// compatibility.
}

// TypeOf returns the type of a.
func TypeOf(a any) *Type {
	typecode, _ := DecomposeInterface(a)
	return (*Type)(typecode)
}

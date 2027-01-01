package main

/*
// Function signatures.
int foo(int a, int b);
void variadic0();
void variadic2(int x, int y, ...);
void variadicNoescape(int *a, ...);
static void staticfunc(int x);
void arrayParam(int a[4]);
void incompleteArrayParam(const int a[]);

// Global variable signatures.
extern int someValue;

void notEscapingFunction(int *a);

// Functions with structs that are passed by value.
typedef struct { int a, b; } pair;
pair structResult(int *p);
int structParam(const pair v, int k);
static void staticStructParam(int k, pair v);
int exportedPrototype(pair v, const char *p);

#cgo noescape notEscapingFunction
#cgo noescape variadicNoescape
*/
import "C"

// Test function signatures.
func accessFunctions() {
	C.foo(3, 4)
	C.variadic0()
	C.variadic2(3, 5)
	C.variadicNoescape(nil)
	C.staticfunc(3)
	C.arrayParam(nil)
	C.incompleteArrayParam(nil)
	C.notEscapingFunction(nil)
	C.structResult(nil)
	C.structParam(C.pair{}, 1)
	C.staticStructParam(1, C.pair{})
	_ = C.structParam
}

//export exportedStructs
func exportedStructs(a, b C.pair, p *C.char, k uint8) C.pair {
	return a
}

//go:noinline
//export exportedPrototype
func exportedPrototype(v C.pair, p *C.char) C.int {
	return v.a
}

func accessGlobals() {
	_ = C.someValue
}

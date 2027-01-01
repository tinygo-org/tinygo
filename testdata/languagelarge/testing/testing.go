// Package testing is a small version of the standard testing package. It uses
// only print, because the standard package is too large for these tests.
package testing

type T struct{ failed bool }

// Error prints args and marks the test as failed.
func (t *T) Error(args ...any) {
	t.failed = true
	for _, arg := range args {
		print(arg, " ")
	}
	println()
}

type Test struct {
	Name string
	F    func(*T)
}

// Main runs the tests and prints PASS if none of them failed.
func Main(tests []Test) {
	result := "PASS"
	for _, test := range tests {
		t := &T{}
		test.F(t)
		if t.failed {
			println("--- FAIL:", test.Name)
			result = "FAIL"
		}
	}
	println(result)
}

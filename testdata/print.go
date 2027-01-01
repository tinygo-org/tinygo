package main

func main() {
	// test basic printing
	println("hello world!")
	println(42)
	println(100000000)

	// check that this one doesn't print an extra space between args
	print("a", "b", "c")
	println()
	// ..but this one does
	println("a", "b", "c")

	// print integers
	println(uint8(123))
	println(int8(123))
	println(int8(-123))
	println(uint16(12345))
	println(int16(12345))
	println(int16(-12345))
	println(uint32(12345678))
	println(int32(12345678))
	println(int32(-12345678))
	println(uint64(123456789012))
	println(int64(123456789012))
	println(int64(-123456789012))

	// print float64
	println(3.14)
	println(89998.975, -0.1, 0.0)
	println(1.7976931348623157e308, 5e-324)

	// print float32
	println(float32(3.14))
	println(float32(16777215), float32(-0.1), float32(0))
	println(float32(3.4028234663852886e38), float32(1e-45))

	// print complex128
	println(5 + 1.2345i)

	// print interface
	println(interface{}(nil))
	println(interface{}(true))
	println(interface{}("foobar"))
	println(interface{}(int64(-3)))
	println(interface{}(uint64(3)))
	println(interface{}(int(-3)))
	println(interface{}(uint(3)))

	// print map
	println(map[string]int{"three": 3, "five": 5})

	// TODO: print pointer

	// print bool
	println(true, false)

	// print slice
	println([]byte(nil))
	println([]int(nil))
}

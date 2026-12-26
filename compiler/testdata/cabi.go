package main

// Small integers in C functions are sign or zero extended on riscv64.

//export extern
func extern(a int8, b uint8, c int16, d uint16, e int32, f uint32, g int64, h bool, i string, j uint8) uint32

type number int32

//export exported
func exported(a number) bool {
	return a == 0
}

func internal(a int32) uint32 {
	return extern(1, 2, 3, 4, a, 6, 7, exported(number(a)), "", 8)
}

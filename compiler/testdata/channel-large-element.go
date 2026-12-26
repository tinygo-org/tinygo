package main

func makeLargeElementChan(size int) chan [32 << 20]byte {
	return make(chan [32 << 20]byte, size)
}

func makeEmptyStructChan(size int) chan struct{} {
	return make(chan struct{}, size)
}

//go:build esp32s3

package interrupt

// Called from the default espradio_user_exception in targets/esp32s3-interrupts.S.
//
//export handleException
func handleException(cause uint32, epc, excvaddr uintptr) {
	println("*** Exception:     pc:", epc)
	println("*** Exception:  cause:", cause)
	println("*** Exception:  vaddr:", excvaddr)
}

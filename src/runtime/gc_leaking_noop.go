//go:build gc.leaking && baremetal && !uefi && esp8266_wifi

package runtime

//export tinygo_scanstack
func tinygo_scanstack(sp uintptr) {
}

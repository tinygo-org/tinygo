//go:build (bcm2711 || bcm2835 || bcm2836 || bcm2837) && !scheduler.cores

package runtime

//export bcm283x_return_to_uboot
func returnToUBoot(code int)

func exit(code int) {
	returnToUBoot(code)
}

func abort() {
	returnToUBoot(1)
}

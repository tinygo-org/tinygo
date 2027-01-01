//go:build esp8266 && esp8266_wifi

package runtime

func waitForEvents() {
	tinygo_wifi_poll()
	sleepTicks(nanosecondsToTicks(200000))
}

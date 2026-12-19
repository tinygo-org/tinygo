//go:build esp8266 && !esp8266_wifi

package runtime

func esp8266WiFiPollInterval() timeUnit { return 0 }
func esp8266WiFiPreinit()               {}
func esp8266WiFiPoll()                  {}

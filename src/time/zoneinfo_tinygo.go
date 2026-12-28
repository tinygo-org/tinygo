package time

import "syscall"

// This target has no file system, so never look for zoneinfo files.
var platformZoneSources = []string{}

// Like initLocal in zoneinfo_unix.go, but TZ is only looked up in time/tzdata.
func initLocal() {
	tz, _ := syscall.Getenv("TZ")
	if tz != "" && tz[0] == ':' {
		tz = tz[1:]
	}
	if tz != "" && tz != "UTC" && tz[0] != '/' && loadFromEmbeddedTZData != nil {
		if data, err := loadFromEmbeddedTZData(tz); err == nil {
			if z, err := LoadLocationFromTZData(tz, []byte(data)); err == nil {
				localLoc = *z
				return
			}
		}
	}
	localLoc.name = "UTC"
}

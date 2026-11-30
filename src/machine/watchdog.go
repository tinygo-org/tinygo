//go:build machine.watchdog

package machine

import "machine/watchdog"

// WatchdogConfig holds configuration for the watchdog timer.
//
// Deprecated: use watchdog.Config from the machine/watchdog package.
//
//go:fix inline
type WatchdogConfig = watchdog.Config

// WatchdogMaxTimeout is the maximum watchdog timeout in milliseconds.
//
// Deprecated: use watchdog.MaxTimeout from the machine/watchdog package.
//
//go:fix inline
const WatchdogMaxTimeout = watchdog.MaxTimeout

// Watchdog provides access to the hardware watchdog.
//
// Deprecated: use the machine/watchdog package.
var Watchdog = &watchdogImpl{}

type watchdogImpl struct{}

// Configure the watchdog.
//
// Deprecated: use watchdog.Configure from the machine/watchdog package.
func (wd *watchdogImpl) Configure(config WatchdogConfig) error {
	return watchdog.Configure(config)
}

// Start starts the watchdog.
//
// Deprecated: use watchdog.Start from the machine/watchdog package.
func (wd *watchdogImpl) Start() error {
	return watchdog.Start()
}

// Update the watchdog, indicating that the app is healthy.
//
// Deprecated: use watchdog.Update from the machine/watchdog package.
func (wd *watchdogImpl) Update() {
	watchdog.Update()
}

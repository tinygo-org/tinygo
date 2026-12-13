//go:build !scheduler.cores

package cdc

func lockTx() bool { return false }

func unlockTx(locked bool) {}

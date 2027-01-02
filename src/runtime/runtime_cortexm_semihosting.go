//go:build cortexm && (qemu || rp2040js)

package runtime

import "device/arm"

func abort() {
	exit(1)
}

func exit(code int) {
	if code == 0 {
		arm.SemihostingCall(arm.SemihostingReportException, arm.SemihostingApplicationExit)
	} else {
		arm.SemihostingCall(arm.SemihostingReportException, arm.SemihostingRunTimeErrorUnknown)
	}

	// Lock up when no debugger or emulator handles the call.
	for {
		arm.WFI()
	}
}

package wintray

// Windows power / session message constants used by the tray HWND.
const (
	wmPowerBroadcast   = 0x0218
	wmWTSSessionChange = 0x02B3

	pbtAPMSuspend         = 0x0004
	pbtAPMResumeSuspend   = 0x0007
	pbtAPMResumeAutomatic = 0x0012

	wtsSessionUnlock = 0x8

	notifyForThisSession = 0
)

// IsSuspendPowerEvent reports whether the Win32 message should LockAll bridges.
func IsSuspendPowerEvent(msg, wParam uintptr) bool {
	return msg == wmPowerBroadcast && wParam == pbtAPMSuspend
}

// IsWakePowerEvent reports whether the Win32 message should schedule OnPowerWake.
func IsWakePowerEvent(msg, wParam uintptr) bool {
	if msg == wmPowerBroadcast {
		return wParam == pbtAPMResumeSuspend || wParam == pbtAPMResumeAutomatic
	}
	if msg == wmWTSSessionChange {
		return wParam == wtsSessionUnlock
	}
	return false
}

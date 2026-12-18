package wintray

import "testing"

func TestIsSuspendPowerEvent(t *testing.T) {
	if !IsSuspendPowerEvent(wmPowerBroadcast, pbtAPMSuspend) {
		t.Fatal("APMSUSPEND should suspend")
	}
	if IsSuspendPowerEvent(wmPowerBroadcast, pbtAPMResumeSuspend) {
		t.Fatal("resume must not suspend")
	}
	if IsSuspendPowerEvent(wmWTSSessionChange, wtsSessionUnlock) {
		t.Fatal("session unlock must not suspend")
	}
}

func TestIsWakePowerEvent(t *testing.T) {
	if !IsWakePowerEvent(wmPowerBroadcast, pbtAPMResumeSuspend) {
		t.Fatal("RESUMESUSPEND should wake")
	}
	if !IsWakePowerEvent(wmPowerBroadcast, pbtAPMResumeAutomatic) {
		t.Fatal("RESUMEAUTOMATIC should wake")
	}
	if !IsWakePowerEvent(wmWTSSessionChange, wtsSessionUnlock) {
		t.Fatal("WTS unlock should wake")
	}
	if IsWakePowerEvent(wmPowerBroadcast, pbtAPMSuspend) {
		t.Fatal("suspend must not wake")
	}
	if IsWakePowerEvent(wmTimer, 1) {
		t.Fatal("timer must not wake")
	}
}

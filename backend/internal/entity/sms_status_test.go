package entity

import "testing"

func TestReceivedIsTerminalAndDoesNotChangeOutgoingPendingTransitions(t *testing.T) {
	if got := NextStatuses(SmsDirectionIncoming, SmsStatusReceived); len(got) != 0 {
		t.Fatalf("NextStatuses(received) = %v, want no next statuses", got)
	}
	if CanTransition(SmsDirectionOutgoing, SmsStatusPending, SmsStatusReceived) {
		t.Fatal("outgoing pending SMS must not transition to received")
	}
	if !CanTransition(SmsDirectionOutgoing, SmsStatusPending, SmsStatusOnDevice) {
		t.Fatal("outgoing pending to on_device transition should remain valid")
	}
}

func TestLifecycleRejectsTransitionsForOtherDirections(t *testing.T) {
	if CanTransition(SmsDirectionIncoming, SmsStatusPending, SmsStatusOnDevice) {
		t.Fatal("incoming SMS must not follow outgoing transitions")
	}
	if CanTransition(SmsDirection("unknown"), SmsStatusPending, SmsStatusOnDevice) {
		t.Fatal("unknown direction must not allow transitions")
	}
}

func TestOnDeviceWireStatus(t *testing.T) {
	if !CanTransition(SmsDirectionOutgoing, SmsStatusPending, SmsStatus("on_device")) {
		t.Fatal("pending must transition to on_device")
	}
	if CanTransition(SmsDirectionOutgoing, SmsStatusPending, SmsStatus("processing")) {
		t.Fatal("legacy processing must not remain a current wire status")
	}
}

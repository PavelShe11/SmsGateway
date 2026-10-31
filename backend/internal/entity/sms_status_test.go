package entity

import "testing"

func TestReceivedIsTerminalAndDoesNotChangeOutgoingPendingTransitions(t *testing.T) {
	if got := NextStatuses(SmsDirectionIncoming, SmsStatusReceived); len(got) != 0 {
		t.Fatalf("NextStatuses(received) = %v, want no next statuses", got)
	}
	if CanTransition(SmsDirectionOutgoing, SmsStatusPending, SmsStatusReceived) {
		t.Fatal("outgoing pending SMS must not transition to received")
	}
	if !CanTransition(SmsDirectionOutgoing, SmsStatusPending, SmsStatusProcessing) {
		t.Fatal("outgoing pending to processing transition should remain valid")
	}
}

func TestLifecycleRejectsTransitionsForOtherDirections(t *testing.T) {
	if CanTransition(SmsDirectionIncoming, SmsStatusPending, SmsStatusProcessing) {
		t.Fatal("incoming SMS must not follow outgoing transitions")
	}
	if CanTransition(SmsDirection("unknown"), SmsStatusPending, SmsStatusProcessing) {
		t.Fatal("unknown direction must not allow transitions")
	}
}

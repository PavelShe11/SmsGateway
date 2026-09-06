package controller

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestEventBus_DeliversToAllSubscribersOfSameUser(t *testing.T) {
	bus := NewEventBus()
	userID := uuid.New()
	ch1, cancel1 := bus.Subscribe(userID)
	ch2, cancel2 := bus.Subscribe(userID)
	defer cancel1()
	defer cancel2()

	bus.Publish(userID, "sms")

	for _, ch := range []<-chan string{ch1, ch2} {
		select {
		case kind := <-ch:
			if kind != "sms" {
				t.Fatalf("got %q, want sms", kind)
			}
		case <-time.After(time.Second):
			t.Fatal("subscriber did not receive event")
		}
	}
}

func TestEventBus_OtherUsersNotAffected(t *testing.T) {
	bus := NewEventBus()
	userA, userB := uuid.New(), uuid.New()
	chA, cancelA := bus.Subscribe(userA)
	chB, cancelB := bus.Subscribe(userB)
	defer cancelA()
	defer cancelB()

	bus.Publish(userA, "sms")

	select {
	case <-chA:
	case <-time.After(time.Second):
		t.Fatal("userA should have received the event")
	}
	select {
	case <-chB:
		t.Fatal("userB must not receive userA's event")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestEventBus_PublishDoesNotBlockOnFullSubscriber(t *testing.T) {
	bus := NewEventBus()
	userID := uuid.New()
	_, cancel := bus.Subscribe(userID)
	defer cancel()

	done := make(chan struct{})
	go func() {
		// Подписчик канал не читает — буфер переполнится, и без select/default
		// это заблокировало бы Publish (а с ним — обработчик NOTIFY) навсегда.
		for i := 0; i < eventBuffer+5; i++ {
			bus.Publish(userID, "sms")
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Publish must not block when subscriber buffer is full")
	}
}

func TestEventBus_CancelIsIdempotentAndCleansUpEmptyUser(t *testing.T) {
	bus := NewEventBus()
	userID := uuid.New()
	_, cancel := bus.Subscribe(userID)

	cancel()
	cancel() // повторный вызов не должен паниковать

	if _, ok := bus.subs[userID]; ok {
		t.Fatal("empty user entry must be removed after last unsubscribe")
	}
}

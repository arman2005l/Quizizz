package service

import "testing"

func TestEventHubSlowSubscriber(t *testing.T) {
	hub := NewEventHub()
	slow, stopSlow := hub.Subscribe(1)
	defer stopSlow()
	fast, stopFast := hub.Subscribe(1)
	defer stopFast()
	other, stopOther := hub.Subscribe(2)
	defer stopOther()
	for i := range 100 {
		event := ExamEvent{Kind: "participant_progress", ParticipantID: int64(i)}
		hub.Publish(1, event)
		select {
		case got := <-fast:
			if got != event {
				t.Fatalf("got %+v, want %+v", got, event)
			}
		default:
			t.Fatal("fast subscriber missed event")
		}
	}
	if hub.SubscriberCount(1) != 1 {
		t.Fatal("slow subscriber not removed")
	}
	for range slow {
	}
	select {
	case <-other:
		t.Fatal("event crossed exam boundary")
	default:
	}
	stopFast()
	stopFast()
	if hub.SubscriberCount(1) != 0 {
		t.Fatal("subscriber leaked")
	}
}

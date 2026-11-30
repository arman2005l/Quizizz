package service

import "sync"

type ExamEvent struct {
	Kind          string
	ParticipantID int64
}

type EventPublisher interface {
	Publish(examID int64, event ExamEvent)
}

type EventHub struct {
	mu   sync.Mutex
	subs map[int64]map[chan ExamEvent]struct{}
}

func NewEventHub() *EventHub {
	return &EventHub{subs: make(map[int64]map[chan ExamEvent]struct{})}
}

func (hub *EventHub) Subscribe(examID int64) (<-chan ExamEvent, func()) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	ch := make(chan ExamEvent, 64)
	if hub.subs[examID] == nil {
		hub.subs[examID] = make(map[chan ExamEvent]struct{})
	}
	hub.subs[examID][ch] = struct{}{}
	return ch, func() {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		hub.remove(examID, ch)
	}
}

func (hub *EventHub) remove(examID int64, ch chan ExamEvent) {
	if _, ok := hub.subs[examID][ch]; ok {
		delete(hub.subs[examID], ch)
		close(ch)
		if len(hub.subs[examID]) == 0 {
			delete(hub.subs, examID)
		}
	}
}

func (hub *EventHub) Publish(examID int64, event ExamEvent) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	for ch := range hub.subs[examID] {
		select {
		case ch <- event:
		default:
			hub.remove(examID, ch)
		}
	}
}

func (hub *EventHub) SubscriberCount(examID int64) int {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return len(hub.subs[examID])
}

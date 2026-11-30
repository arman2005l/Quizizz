package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"quickquiz/internal/store"
	"time"
)

func (api *quizAPI) snapshot(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, _, examID int64) {
	data, err := api.store.LiveSnapshot(r.Context(), owner, examID)
	api.respond(w, r, http.StatusOK, data, err)
}

func (api *quizAPI) events(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, _, examID int64) {
	ctx := r.Context()
	if _, err := api.store.LiveExam(ctx, owner, examID); err != nil {
		api.respond(w, r, http.StatusOK, nil, err)
		return
	}
	updates, unsubscribe := api.store.Events.Subscribe(examID)
	defer unsubscribe()
	snapshot, err := api.store.LiveSnapshot(ctx, owner, examID)
	if err != nil {
		api.respond(w, r, http.StatusOK, nil, err)
		return
	}
	controller := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	write := func(message string) bool {
		if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return false
		}
		if _, err := fmt.Fprint(w, message); err != nil {
			return false
		}
		return controller.Flush() == nil
	}
	send := func(kind string, data any) bool {
		payload, err := json.Marshal(data)
		return err == nil && write(fmt.Sprintf("event: %s\ndata: %s\n\n", kind, payload))
	}
	if !send("snapshot", snapshot) {
		return
	}
	phase := snapshot.Phase
	entryEnd := snapshot.Exam.EntryEndsAt
	refreshPhase := func() bool {
		exam, err := api.store.LiveExam(ctx, owner, examID)
		if err != nil {
			return false
		}
		if exam.Phase != phase || !exam.EntryEndsAt.Equal(entryEnd) {
			phase, entryEnd = exam.Phase, exam.EntryEndsAt
			return send("phase_changed", exam)
		}
		return true
	}
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	phaseTick := time.NewTicker(time.Second)
	defer phaseTick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			if !write(": heartbeat\n\n") {
				return
			}
		case <-phaseTick.C:
			if !refreshPhase() {
				return
			}
		case event, ok := <-updates:
			if !ok {
				return
			}
			if event.Kind == "phase_changed" {
				if !refreshPhase() {
					return
				}
				continue
			}
			if event.Kind == "participant_removed" {
				if !send(event.Kind, map[string]int64{"id": event.ParticipantID}) {
					return
				}
				continue
			}
			participant, err := api.store.LiveParticipant(ctx, examID, event.ParticipantID)
			if err != nil {
				return
			}
			if event.Kind == "participant_progress" {
				if !send(event.Kind, map[string]int64{"id": participant.ID, "answered_count": participant.AnsweredCount}) {
					return
				}
			} else if !send(event.Kind, participant) {
				return
			}
		}
	}
}

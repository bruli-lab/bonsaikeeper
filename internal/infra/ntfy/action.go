package ntfy

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
)

const (
	ActionDone     ActionKind = "done"
	ActionPostpone ActionKind = "postpone"
)

type ActionKind string

type InvalidActionError struct {
	body string
}

func (e InvalidActionError) Error() string {
	return fmt.Sprintf("invalid action %q", e.body)
}

type Action struct {
	ScheduleID uuid.UUID  `json:"schedule_id"`
	OwnerID    uuid.UUID  `json:"owner_id"`
	DueOn      string     `json:"due_on"`
	Kind       ActionKind `json:"action"`
}

func (a Action) encode() string {
	data, _ := json.Marshal(a)
	return string(data)
}

func decodeAction(body string) (Action, error) {
	var a Action
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		return Action{}, InvalidActionError{body: body}
	}
	if a.ScheduleID == uuid.Nil || a.OwnerID == uuid.Nil || a.DueOn == "" || (a.Kind != ActionDone && a.Kind != ActionPostpone) {
		return Action{}, InvalidActionError{body: body}
	}
	return a, nil
}

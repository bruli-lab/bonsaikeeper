package ntfy

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/go-core/cqs"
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
	ScheduleID    uuid.UUID  `json:"schedule_id,omitzero"`
	PlannedWorkID uuid.UUID  `json:"planned_work_id,omitzero"`
	OwnerID       uuid.UUID  `json:"owner_id"`
	DueOn         string     `json:"due_on"`
	Kind          ActionKind `json:"action"`
}

func (a *Action) encode() string {
	data, _ := json.Marshal(a)
	return string(data)
}

func decodeAction(body string) (Action, error) {
	var a Action
	if err := json.Unmarshal([]byte(body), &a); err != nil {
		return Action{}, InvalidActionError{body: body}
	}
	if (a.ScheduleID == uuid.Nil) == (a.PlannedWorkID == uuid.Nil) || a.OwnerID == uuid.Nil || a.DueOn == "" ||
		(a.Kind != ActionDone && a.Kind != ActionPostpone) {
		return Action{}, InvalidActionError{body: body}
	}
	return a, nil
}

func (a *Action) command(at time.Time) cqs.Command {
	switch {
	case a.PlannedWorkID != uuid.Nil && a.Kind == ActionPostpone:
		return app.PostponePlannedWorkCmd{ID: a.PlannedWorkID, OwnerID: a.OwnerID, ExpectedDueOn: a.DueOn, At: at}
	case a.PlannedWorkID != uuid.Nil:
		return app.DoPlannedWorkCmd{ID: a.PlannedWorkID, OwnerID: a.OwnerID, ExpectedDueOn: a.DueOn, At: at}
	case a.Kind == ActionPostpone:
		return app.PostponeScheduleCmd{ID: a.ScheduleID, OwnerID: a.OwnerID, ExpectedDueOn: a.DueOn, At: at}
	default:
		return app.DoScheduleCmd{ID: a.ScheduleID, OwnerID: a.OwnerID, ApplicationID: uuid.New(), ExpectedDueOn: a.DueOn, At: at}
	}
}

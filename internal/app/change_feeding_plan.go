package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	DeleteFeedingBottleCmdName = "delete_feeding_bottle"
	SkipFeedingWeekCmdName     = "skip_feeding_week"
	PostponeFeedingWeekCmdName = "postpone_feeding_week"
	PauseFeedingPlanCmdName    = "pause_feeding_plan"
)

type DeleteFeedingBottleCmd struct {
	PlanID   uuid.UUID
	BottleID uuid.UUID
	OwnerID  uuid.UUID
	At       time.Time
}

func (DeleteFeedingBottleCmd) Name() string {
	return DeleteFeedingBottleCmdName
}

type SkipFeedingWeekCmd struct {
	PlanID  uuid.UUID
	OwnerID uuid.UUID
	Year    int
	Week    int
	Skip    bool
	At      time.Time
}

func (SkipFeedingWeekCmd) Name() string {
	return SkipFeedingWeekCmdName
}

type PostponeFeedingWeekCmd struct {
	PlanID  uuid.UUID
	OwnerID uuid.UUID
	Year    int
	Week    int
	To      string
	At      time.Time
}

func (PostponeFeedingWeekCmd) Name() string {
	return PostponeFeedingWeekCmdName
}

type PauseFeedingPlanCmd struct {
	PlanID  uuid.UUID
	OwnerID uuid.UUID
	Paused  bool
	At      time.Time
}

func (PauseFeedingPlanCmd) Name() string {
	return PauseFeedingPlanCmdName
}

type ChangeFeedingPlan struct {
	changer planChanger
	tracer  trace.Tracer
}

func (c *ChangeFeedingPlan) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := c.tracer.Start(ctx, "ChangeFeedingPlan", trace.WithAttributes(attribute.String("command", cmd.Name())))
	defer span.End()
	var (
		planID, ownerID uuid.UUID
		at              time.Time
		apply           func(p *care.FeedingPlan, now time.Time) error
	)
	switch co := cmd.(type) {
	case DeleteFeedingBottleCmd:
		planID, ownerID, at = co.PlanID, co.OwnerID, co.At
		apply = func(p *care.FeedingPlan, now time.Time) error { return p.DeleteBottle(co.BottleID, now) }
	case SkipFeedingWeekCmd:
		planID, ownerID, at = co.PlanID, co.OwnerID, co.At
		apply = func(p *care.FeedingPlan, now time.Time) error {
			if co.Skip {
				return p.Skip(care.YearWeek{Year: co.Year, Week: co.Week}, now)
			}
			return p.Unskip(care.YearWeek{Year: co.Year, Week: co.Week}, now)
		}
	case PostponeFeedingWeekCmd:
		planID, ownerID, at = co.PlanID, co.OwnerID, co.At
		apply = func(p *care.FeedingPlan, now time.Time) error {
			return postponeWeek(p, care.YearWeek{Year: co.Year, Week: co.Week}, co.To, now)
		}
	case PauseFeedingPlanCmd:
		planID, ownerID, at = co.PlanID, co.OwnerID, co.At
		apply = func(p *care.FeedingPlan, now time.Time) error {
			p.SetPaused(co.Paused, now)
			return nil
		}
	default:
		return nil, recordError(span, cqs.NewInvalidCommandError(PostponeFeedingWeekCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("plan.id", planID.String()), attribute.String("user.id", ownerID.String()))
	if err := c.changer.change(ctx, planID, ownerID, at, apply); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "feeding plan changed")
	return nil, nil
}

func postponeWeek(p *care.FeedingPlan, week care.YearWeek, value string, now time.Time) error {
	if current, ok := p.Current(); !ok || current.YearWeek != week {
		return care.ErrWeekNotPending
	}
	to := care.DateOf(now).AddDays(1)
	if value != "" {
		parsed, err := care.ParseDate(value)
		if err != nil {
			return care.ErrInvalidNextOn
		}
		to = parsed
	}
	return p.Postpone(to, now)
}

func NewChangeFeedingPlan(users UserRepository, plans FeedingPlanRepository, tracer trace.Tracer) *ChangeFeedingPlan {
	return &ChangeFeedingPlan{changer: planChanger{users: users, plans: plans}, tracer: tracer}
}

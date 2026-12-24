package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const UpdateAlertThresholdsCmdName = "update_alert_thresholds"

type AlertThresholdsInput struct {
	Postponements     string
	WireOnMonths      string
	CaseQuietDays     string
	TreeForgottenDays string
	TreeNoPhotoMonths string
}

func (in *AlertThresholdsInput) thresholds() (alert.Thresholds, error) {
	var th alert.Thresholds
	for _, field := range []struct {
		value  string
		target *int
	}{
		{value: in.Postponements, target: &th.Postponements},
		{value: in.WireOnMonths, target: &th.WireOnMonths},
		{value: in.CaseQuietDays, target: &th.CaseQuietDays},
		{value: in.TreeForgottenDays, target: &th.TreeForgottenDays},
		{value: in.TreeNoPhotoMonths, target: &th.TreeNoPhotoMonths},
	} {
		parsed, err := strconv.Atoi(strings.TrimSpace(field.value))
		if err != nil {
			return alert.Thresholds{}, alert.ErrInvalidThresholds
		}
		*field.target = parsed
	}
	return th, nil
}

type UpdateAlertThresholdsCmd struct {
	UserID     uuid.UUID
	Thresholds AlertThresholdsInput
	At         time.Time
}

func (UpdateAlertThresholdsCmd) Name() string {
	return UpdateAlertThresholdsCmdName
}

type UpdateAlertThresholds struct {
	users  UserRepository
	tracer trace.Tracer
}

func (u *UpdateAlertThresholds) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateAlertThresholds")
	defer span.End()
	co, ok := cmd.(UpdateAlertThresholdsCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateAlertThresholdsCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.UserID.String()))
	thresholds, err := co.Thresholds.thresholds()
	if err != nil {
		return nil, recordError(span, err)
	}
	found, err := u.users.FindByID(ctx, co.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = found.SetAlertThresholds(thresholds, co.At); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.users.Update(ctx, found); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "alert thresholds updated")
	return nil, nil
}

func NewUpdateAlertThresholds(users UserRepository, tracer trace.Tracer) *UpdateAlertThresholds {
	return &UpdateAlertThresholds{users: users, tracer: tracer}
}

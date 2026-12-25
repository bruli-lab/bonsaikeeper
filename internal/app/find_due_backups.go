package app

import (
	"context"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindDueBackupsQueryName = "find_due_backups"

type FindDueBackupsQuery struct {
	Now time.Time
}

func (FindDueBackupsQuery) Name() string {
	return FindDueBackupsQueryName
}

type FindDueBackups struct {
	users   UserRepository
	trees   TreeRepository
	backups BackupRepository
	tracer  trace.Tracer
}

func (h *FindDueBackups) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := h.tracer.Start(ctx, "FindDueBackups")
	defer span.End()
	q, ok := query.(FindDueBackupsQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindDueBackupsQueryName, query.Name()))
	}
	candidates, err := h.backups.FindCandidates(ctx)
	if err != nil {
		return nil, recordError(span, err)
	}
	due := make([]uuid.UUID, 0, len(candidates))
	for _, b := range candidates {
		owner, err := h.users.FindByID(ctx, b.OwnerID())
		if err != nil {
			return nil, recordError(span, err)
		}
		if !b.Due(q.Now, owner.Timezone().Location()) {
			continue
		}
		trees, err := h.trees.FindByOwner(ctx, b.OwnerID())
		if err != nil {
			return nil, recordError(span, err)
		}
		if len(trees) > 0 {
			due = append(due, b.OwnerID())
		}
	}
	span.SetAttributes(attribute.Int("backups.due", len(due)))
	span.SetStatus(codes.Ok, "due backups found")
	return due, nil
}

func NewFindDueBackups(users UserRepository, trees TreeRepository, backups BackupRepository, tracer trace.Tracer) *FindDueBackups {
	return &FindDueBackups{users: users, trees: trees, backups: backups, tracer: tracer}
}

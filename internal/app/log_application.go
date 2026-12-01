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

const LogApplicationCmdName = "log_application"

type LogApplicationCmd struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	Input      ApplicationInput
	SpeciesIDs []uuid.UUID
	At         time.Time
}

func (LogApplicationCmd) Name() string {
	return LogApplicationCmdName
}

type LogApplication struct {
	writer applicationWriter
	trees  TreeRepository
	tracer trace.Tracer
}

func (l *LogApplication) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := l.tracer.Start(ctx, "LogApplication")
	defer span.End()
	co, ok := cmd.(LogApplicationCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(LogApplicationCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("application.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if len(co.SpeciesIDs) == 0 {
		return nil, recordError(span, care.ErrInvalidSpecies)
	}
	details, now, err := l.writer.prepare(ctx, co.OwnerID, &co.Input, co.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	trees, err := l.trees.FindByOwner(ctx, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	treeIDs, speciesIDs := activeTreesOf(trees, co.SpeciesIDs)
	if len(treeIDs) == 0 {
		return nil, recordError(span, care.ErrNoTrees)
	}
	a, err := care.New(co.ID, co.OwnerID, &details, speciesIDs, treeIDs, now)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = l.writer.applications.Add(ctx, a); err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("trees.count", len(treeIDs)))
	span.SetStatus(codes.Ok, "application logged")
	return nil, nil
}

func NewLogApplication(users UserRepository, products ProductRepository, trees TreeRepository, applications ApplicationRepository, tracer trace.Tracer) *LogApplication {
	return &LogApplication{writer: applicationWriter{users: users, products: products, applications: applications}, trees: trees, tracer: tracer}
}

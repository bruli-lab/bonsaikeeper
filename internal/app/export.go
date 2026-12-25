package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	ExportQueryName = "export"
	exportFormat    = "bonsai-keeper-export"
	exportVersion   = 1
)

type ExportQuery struct {
	OwnerID uuid.UUID
	At      time.Time
}

func (ExportQuery) Name() string {
	return ExportQueryName
}

type ExportPhotoView struct {
	ID        uuid.UUID
	SubjectID uuid.UUID
	Subject   string
	Label     bool
	TakenOn   string
	Format    string
}

type ExportView struct {
	Data   []byte
	Photos []ExportPhotoView
}

type exportDocument struct {
	Format     string                       `json:"format"`
	Version    int                          `json:"version"`
	Schema     int64                        `json:"schema"`
	ExportedAt time.Time                    `json:"exported_at"`
	Tables     map[string][]json.RawMessage `json:"tables"`
}

type Export struct {
	products ProductRepository
	trees    TreeRepository
	photos   PhotoRepository
	tables   ExportReader
	tracer   trace.Tracer
}

func (e *Export) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := e.tracer.Start(ctx, "Export")
	defer span.End()
	q, ok := query.(ExportQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ExportQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()))
	data, err := exportData(ctx, e.tables, q.OwnerID, q.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	photos, err := e.photoViews(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("export.bytes", len(data)), attribute.Int("photos.count", len(photos)))
	span.SetStatus(codes.Ok, "export read")
	return ExportView{Data: data, Photos: photos}, nil
}

func exportData(ctx context.Context, reader ExportReader, ownerID uuid.UUID, at time.Time) ([]byte, error) {
	tables, err := reader.Tables(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	schema, err := reader.Schema(ctx)
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(exportDocument{Format: exportFormat, Version: exportVersion, Schema: schema, ExportedAt: at, Tables: tables}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to encode the export: %w", err)
	}
	return data, nil
}

func (e *Export) photoViews(ctx context.Context, ownerID uuid.UUID) ([]ExportPhotoView, error) {
	names, err := treeNames(ctx, e.trees, ownerID)
	if err != nil {
		return nil, err
	}
	products, err := e.products.FindVisible(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	labels := make(map[uuid.UUID]string, len(products))
	for _, p := range products {
		labels[p.ID()] = p.Details().Name.String()
	}
	found, err := e.photos.FindByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	views := make([]ExportPhotoView, 0, len(found))
	for _, p := range found {
		views = append(views, exportPhotoView(p, names, labels))
	}
	return views, nil
}

func exportPhotoView(p *photo.Photo, trees, products map[uuid.UUID]string) ExportPhotoView {
	v := ExportPhotoView{
		ID: p.ID(), SubjectID: p.TreeID(), Subject: trees[p.TreeID()], Label: p.IsLabel(), TakenOn: p.TakenOn().String(), Format: p.File().Format.String(),
	}
	if v.Label {
		v.SubjectID, v.Subject = p.ProductID(), products[p.ProductID()]
	}
	return v
}

func NewExport(products ProductRepository, trees TreeRepository, photos PhotoRepository, tables ExportReader, tracer trace.Tracer) *Export {
	return &Export{products: products, trees: trees, photos: photos, tables: tables, tracer: tracer}
}

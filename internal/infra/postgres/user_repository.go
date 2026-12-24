package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	uniqueViolation = "23505"
	userColumns     = "id, email, display_name, timezone, role, password_hash, created_at, updated_at, ntfy_topic, reminder_at, reminder_locale, " +
		"dosing_water_litres, dosing_mix_ml, alert_postponements, alert_wire_on_months, alert_case_quiet_days, alert_tree_forgotten_days, " +
		"alert_tree_no_photo_months"
	insertUser = "INSERT INTO users (" + userColumns + ") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)"
)

type UserRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewUserRepository(pool *pgxpool.Pool, tracer trace.Tracer) *UserRepository {
	return &UserRepository{pool: pool, tracer: tracer}
}

func (r *UserRepository) Count(ctx context.Context) (int, error) {
	ctx, span := r.tracer.Start(ctx, "UserRepository.Count")
	defer span.End()
	var count int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil {
		return 0, recordError(span, fmt.Errorf("failed to count users: %w", err))
	}
	span.SetStatus(codes.Ok, "users counted")
	return count, nil
}

func (r *UserRepository) FindByID(ctx context.Context, id uuid.UUID) (*user.User, error) {
	ctx, span := r.tracer.Start(ctx, "UserRepository.FindByID", trace.WithAttributes(attribute.String("user.id", id.String())))
	defer span.End()
	u, err := scanUser(r.pool.QueryRow(ctx, "SELECT "+userColumns+" FROM users WHERE id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "user found")
	return u, nil
}

func (r *UserRepository) FindByEmail(ctx context.Context, email user.Email) (*user.User, error) {
	ctx, span := r.tracer.Start(ctx, "UserRepository.FindByEmail")
	defer span.End()
	u, err := scanUser(r.pool.QueryRow(ctx, "SELECT "+userColumns+" FROM users WHERE email = $1", email.String()))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "user found")
	return u, nil
}

func (r *UserRepository) Add(ctx context.Context, u *user.User) error {
	ctx, span := r.tracer.Start(ctx, "UserRepository.Add", trace.WithAttributes(attribute.String("user.id", u.ID().String())))
	defer span.End()
	if _, err := r.pool.Exec(ctx, insertUser, userArgs(u)...); err != nil {
		return recordError(span, insertError(err))
	}
	span.SetStatus(codes.Ok, "user added")
	return nil
}

func (r *UserRepository) AddFirst(ctx context.Context, u *user.User) error {
	ctx, span := r.tracer.Start(ctx, "UserRepository.AddFirst", trace.WithAttributes(attribute.String("user.id", u.ID().String())))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return fmt.Errorf("failed to lock users: %w", err)
		}
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&exists); err != nil {
			return fmt.Errorf("failed to check users: %w", err)
		}
		if exists {
			return user.ErrRegistrationClosed
		}
		if _, err := tx.Exec(ctx, insertUser, userArgs(u)...); err != nil {
			return insertError(err)
		}
		return nil
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "first user added")
	return nil
}

func (r *UserRepository) Update(ctx context.Context, u *user.User) error {
	ctx, span := r.tracer.Start(ctx, "UserRepository.Update", trace.WithAttributes(attribute.String("user.id", u.ID().String())))
	defer span.End()
	th := u.AlertThresholds()
	tag, err := r.pool.Exec(ctx,
		`UPDATE users SET display_name = $2, timezone = $3, password_hash = $4, updated_at = $5, ntfy_topic = $6, reminder_at = $7,
		reminder_locale = $8, dosing_water_litres = $9, dosing_mix_ml = $10, alert_postponements = $11, alert_wire_on_months = $12, alert_case_quiet_days = $13,
		alert_tree_forgotten_days = $14, alert_tree_no_photo_months = $15 WHERE id = $1`,
		u.ID(), u.Name().String(), u.Timezone().String(), u.PasswordHash(), u.UpdatedAt(),
		u.Reminders().Topic(), u.Reminders().At().String(), u.Reminders().Locale(), u.Dosing().WaterLitres(), u.Dosing().MixMl(),
		th.Postponements, th.WireOnMonths, th.CaseQuietDays, th.TreeForgottenDays, th.TreeNoPhotoMonths,
	)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to update user: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, user.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "user updated")
	return nil
}

func userArgs(u *user.User) []any {
	th := u.AlertThresholds()
	return []any{
		u.ID(), u.Email().String(), u.Name().String(), u.Timezone().String(), u.Role().String(), u.PasswordHash(), u.CreatedAt(), u.UpdatedAt(),
		u.Reminders().Topic(), u.Reminders().At().String(), u.Reminders().Locale(), u.Dosing().WaterLitres(), u.Dosing().MixMl(),
		th.Postponements, th.WireOnMonths, th.CaseQuietDays, th.TreeForgottenDays, th.TreeNoPhotoMonths,
	}
}

func insertError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return user.ErrEmailInUse
	}
	return fmt.Errorf("failed to insert user: %w", err)
}

func scanUser(row pgx.Row) (*user.User, error) {
	var (
		id                                        uuid.UUID
		email, name, timezone, role, passwordHash string
		topic, reminderAt, locale                 string
		createdAt, updatedAt                      time.Time
		water, mix                                float64
		th                                        alert.Thresholds
	)
	err := row.Scan(&id, &email, &name, &timezone, &role, &passwordHash, &createdAt, &updatedAt, &topic, &reminderAt, &locale, &water, &mix,
		&th.Postponements, &th.WireOnMonths, &th.CaseQuietDays, &th.TreeForgottenDays, &th.TreeNoPhotoMonths)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, user.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read user: %w", err)
	}
	parsedEmail, err := user.ParseEmail(email)
	if err != nil {
		return nil, fmt.Errorf("invalid stored email of user %s: %w", id, err)
	}
	parsedName, err := user.ParseName(name)
	if err != nil {
		return nil, fmt.Errorf("invalid stored name of user %s: %w", id, err)
	}
	parsedTimezone, err := user.ParseTimezone(timezone)
	if err != nil {
		return nil, fmt.Errorf("invalid stored timezone of user %s: %w", id, err)
	}
	parsedRole, err := user.ParseRole(role)
	if err != nil {
		return nil, fmt.Errorf("invalid stored role of user %s: %w", id, err)
	}
	at, err := user.ParseReminderTime(reminderAt)
	if err != nil {
		return nil, fmt.Errorf("invalid stored reminder time of user %s: %w", id, err)
	}
	reminders, err := user.NewReminders(topic, at, locale)
	if err != nil {
		return nil, fmt.Errorf("invalid stored reminders of user %s: %w", id, err)
	}
	dosing, err := care.NewDosing(water, mix)
	if err != nil {
		return nil, fmt.Errorf("invalid stored dosing of user %s: %w", id, err)
	}
	u := user.Restore(id, parsedEmail, parsedName, parsedTimezone, parsedRole, passwordHash, createdAt, updatedAt)
	u.RestoreReminders(reminders)
	u.RestoreDosing(dosing)
	u.RestoreAlertThresholds(th)
	return u, nil
}

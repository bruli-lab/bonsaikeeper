package app

import (
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/google/uuid"
)

//go:generate go tool moq -out repositories_mock_test.go -pkg app_test . UserRepository SessionRepository PasswordHasher SpeciesRepository ProductRepository TreeRepository PhotoRepository PhotoStorage ImageProcessor ApplicationRepository ScheduleRepository ProblemRepository CaseRepository WorkRepository PlannedWorkRepository AlertFactsReader DismissedAlertRepository ReminderFailureRepository WorkTemplateRepository MemoRepository DoneMemoRepository FeedingPlanRepository DiagnosisAdvisor DiagnosisSuggestionRepository RuleRepository ExportReader BackupRepository BackupStores BackupStore SecretBox RecoveryRepository

type UserRepository interface {
	Count(ctx context.Context) (int, error)
	FindByID(ctx context.Context, id uuid.UUID) (*user.User, error)
	FindByEmail(ctx context.Context, email user.Email) (*user.User, error)
	Add(ctx context.Context, u *user.User) error
	AddFirst(ctx context.Context, u *user.User) error
	Update(ctx context.Context, u *user.User) error
}

type SessionRepository interface {
	Add(ctx context.Context, s *session.Session) error
	FindByTokenHash(ctx context.Context, tokenHash string) (*session.Session, error)
	Delete(ctx context.Context, tokenHash string) error
	DeleteOthers(ctx context.Context, userID uuid.UUID, keepTokenHash string) error
	DeleteExpired(ctx context.Context, now time.Time) error
}

type PasswordHasher interface {
	Hash(ctx context.Context, password user.Password) (string, error)
	Verify(ctx context.Context, password user.Password, hash string) error
}

type SpeciesRepository interface {
	FindAll(ctx context.Context) ([]*species.Species, error)
	FindByID(ctx context.Context, id uuid.UUID) (*species.Species, error)
	Add(ctx context.Context, s *species.Species) error
	Update(ctx context.Context, s *species.Species) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type ProductRepository interface {
	FindVisible(ctx context.Context, userID uuid.UUID) ([]*product.Product, error)
	FindByID(ctx context.Context, id uuid.UUID) (*product.Product, error)
	Add(ctx context.Context, p *product.Product) error
	Update(ctx context.Context, p *product.Product) error
	Delete(ctx context.Context, id uuid.UUID) error
	FindSelected(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	ReplaceSelection(ctx context.Context, userID uuid.UUID, productIDs []uuid.UUID, at time.Time) error
}

type TreeRepository interface {
	FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]*tree.Tree, error)
	CountActiveBySpecies(ctx context.Context, ownerID uuid.UUID) (map[uuid.UUID]int, error)
	FindByID(ctx context.Context, id uuid.UUID) (*tree.Tree, error)
	Add(ctx context.Context, t *tree.Tree) error
	Update(ctx context.Context, t *tree.Tree) error
	MarkDeleted(ctx context.Context, t *tree.Tree) error
	Recover(ctx context.Context, t *tree.Tree) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type PhotoRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*photo.Photo, error)
	FindByTree(ctx context.Context, treeID uuid.UUID) ([]*photo.Photo, error)
	FindByCase(ctx context.Context, caseID uuid.UUID) ([]*photo.Photo, error)
	FindLabel(ctx context.Context, productID uuid.UUID) (*photo.Photo, error)
	Covers(ctx context.Context, ownerID uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
	FindLatest(ctx context.Context, ownerID uuid.UUID, limit int) ([]*photo.Photo, error)
	FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]*photo.Photo, error)
	Add(ctx context.Context, p *photo.Photo) error
	ReplaceLabel(ctx context.Context, p *photo.Photo) (uuid.UUID, error)
	Update(ctx context.Context, p *photo.Photo) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type PhotoStorage interface {
	Put(ctx context.Context, id uuid.UUID, size photo.Size, contentType string, data []byte) error
	Get(ctx context.Context, id uuid.UUID, size photo.Size) (io.ReadCloser, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type ProcessedImage struct {
	File    photo.File
	TakenAt time.Time
	Medium  []byte
	Thumb   []byte
}

type ImageProcessor interface {
	Process(ctx context.Context, data []byte) (*ProcessedImage, error)
}

type ApplicationFilter struct {
	From   care.Date
	To     care.Date
	TreeID uuid.UUID
	CaseID uuid.UUID
}

type SkippedSchedule struct {
	Schedule *care.Schedule
	Finished bool
}

type ApplicationRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*care.Application, error)
	FindByOwner(ctx context.Context, ownerID uuid.UUID, filter *ApplicationFilter) ([]*care.Application, error)
	Add(ctx context.Context, a *care.Application, skipped ...SkippedSchedule) error
	Update(ctx context.Context, a *care.Application) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type ScheduleRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*care.Schedule, error)
	FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]*care.Schedule, error)
	Add(ctx context.Context, s *care.Schedule) error
	Update(ctx context.Context, s *care.Schedule) error
	Delete(ctx context.Context, id uuid.UUID) error
	Complete(ctx context.Context, s *care.Schedule, a *care.Application, finished bool) error
	FindReminderCandidates(ctx context.Context, now time.Time) ([]*care.Schedule, error)
	MarkReminded(ctx context.Context, id uuid.UUID, at time.Time) error
}

type ProblemRepository interface {
	FindVisible(ctx context.Context, userID uuid.UUID) ([]*health.Problem, error)
	FindByID(ctx context.Context, id uuid.UUID) (*health.Problem, error)
	Add(ctx context.Context, p *health.Problem) error
	Update(ctx context.Context, p *health.Problem) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type CaseRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*health.Case, error)
	FindByOwner(ctx context.Context, ownerID, treeID uuid.UUID) ([]*health.Case, error)
	Add(ctx context.Context, c *health.Case) error
	Update(ctx context.Context, c *health.Case, o *health.Observation) error
	Delete(ctx context.Context, id uuid.UUID) error
	FindObservations(ctx context.Context, caseID uuid.UUID) ([]*health.Observation, error)
	FindObservation(ctx context.Context, id uuid.UUID) (*health.Observation, error)
	AddObservation(ctx context.Context, o *health.Observation) error
	DeleteObservation(ctx context.Context, id uuid.UUID) error
}

type WorkRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*work.Work, error)
	FindByOwner(ctx context.Context, ownerID, treeID uuid.UUID) ([]*work.Work, error)
	Add(ctx context.Context, w *work.Work) error
	Update(ctx context.Context, w *work.Work) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type PlannedWorkRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*work.Planned, error)
	FindByOwner(ctx context.Context, ownerID, treeID uuid.UUID) ([]*work.Planned, error)
	Add(ctx context.Context, p *work.Planned) error
	Update(ctx context.Context, p *work.Planned) error
	Delete(ctx context.Context, id uuid.UUID) error
	Complete(ctx context.Context, p *work.Planned, works []*work.Work) error
	FindReminderCandidates(ctx context.Context, now time.Time) ([]*work.Planned, error)
	MarkReminded(ctx context.Context, id uuid.UUID, at time.Time) error
}

type AlertFactsReader interface {
	Facts(ctx context.Context, ownerID uuid.UUID, today care.Date, locale string) (*alert.Facts, error)
}

type DismissedAlertRepository interface {
	FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]string, error)
	Add(ctx context.Context, ownerID uuid.UUID, fingerprint string, at time.Time) error
	Delete(ctx context.Context, ownerID uuid.UUID, fingerprint string) error
	Prune(ctx context.Context, ownerID uuid.UUID, keep []string) error
}

type ReminderFailureRepository interface {
	Record(ctx context.Context, ownerID uuid.UUID, topic string, reason alert.FailureReason, at time.Time) error
	Clear(ctx context.Context, ownerID uuid.UUID) error
}

type WorkTemplateRepository interface {
	FindAll(ctx context.Context) ([]*work.Template, error)
	FindDeclined(ctx context.Context, ownerID, treeID uuid.UUID) ([]uuid.UUID, error)
	Decline(ctx context.Context, ownerID, treeID uuid.UUID, templateIDs []uuid.UUID, at time.Time) error
}

type MemoRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*memo.Memo, error)
	FindByOwner(ctx context.Context, ownerID, treeID, caseID uuid.UUID) ([]*memo.Memo, error)
	Add(ctx context.Context, m *memo.Memo) error
	Update(ctx context.Context, m *memo.Memo) error
	Delete(ctx context.Context, id uuid.UUID) error
	Complete(ctx context.Context, m *memo.Memo, done *memo.Done, finished bool) error
	FindReminderCandidates(ctx context.Context, now time.Time) ([]*memo.Memo, error)
	MarkReminded(ctx context.Context, id uuid.UUID, at time.Time) error
}

type DoneMemoRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*memo.Done, error)
	FindByOwner(ctx context.Context, ownerID, caseID uuid.UUID, limit int) ([]*memo.Done, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type FeedingPlanRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*care.FeedingPlan, error)
	FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]*care.FeedingPlan, error)
	Add(ctx context.Context, p *care.FeedingPlan) error
	Update(ctx context.Context, p *care.FeedingPlan) error
	Complete(ctx context.Context, p *care.FeedingPlan, a *care.Application) error
	Delete(ctx context.Context, id uuid.UUID) error
	FindReminderCandidates(ctx context.Context) ([]*care.FeedingPlan, error)
	MarkReminded(ctx context.Context, id uuid.UUID, at time.Time) error
}

type DiagnosisTree struct {
	ScientificName string
	SpeciesName    string
}

type DiagnosisProblem struct {
	ID    uuid.UUID
	Name  string
	Kind  string
	Signs string
}

type DiagnosisPhoto struct {
	TakenOn string
	JPEG    []byte
}

type DiagnosisRequest struct {
	Locale    string
	Month     time.Month
	DaysSince int
	Trees     []DiagnosisTree
	Parts     []string
	Symptoms  string
	Problems  []DiagnosisProblem
	RuledOut  []uuid.UUID
	Context   string
	Photos    []DiagnosisPhoto
}

type DiagnosisAdvice struct {
	Model      string
	Candidates []health.Candidate
}

type DiagnosisAdvisor interface {
	Suggest(ctx context.Context, req *DiagnosisRequest) (*DiagnosisAdvice, error)
}

type DiagnosisSuggestionRepository interface {
	FindByCase(ctx context.Context, caseID uuid.UUID) (*health.Suggestion, error)
	Save(ctx context.Context, s *health.Suggestion) error
	SaveDismissed(ctx context.Context, s *health.Suggestion) error
	CountSince(ctx context.Context, ownerID uuid.UUID, since time.Time) (int, error)
}

type RuleRepository interface {
	FindByID(ctx context.Context, id uuid.UUID) (*rule.Rule, error)
	FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]*rule.Rule, error)
	Add(ctx context.Context, r *rule.Rule) error
	Update(ctx context.Context, r *rule.Rule) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type ExportReader interface {
	Tables(ctx context.Context, ownerID uuid.UUID) (map[string][]json.RawMessage, error)
	Schema(ctx context.Context) (int64, error)
}

type BackupRepository interface {
	FindByOwner(ctx context.Context, ownerID uuid.UUID) (*backup.Backup, error)
	FindCandidates(ctx context.Context) ([]*backup.Backup, error)
	Save(ctx context.Context, b *backup.Backup) error
	SaveStatus(ctx context.Context, b *backup.Backup) error
	Request(ctx context.Context, ownerID uuid.UUID, at time.Time) error
	Delete(ctx context.Context, ownerID uuid.UUID) error
}

type BackupStores interface {
	Open(destination *backup.Destination, secret backup.Secret) BackupStore
}

type BackupStore interface {
	List(ctx context.Context, prefix string) (map[string]int64, error)
	Get(ctx context.Context, key string, limit int64) ([]byte, error)
	Put(ctx context.Context, key, contentType string, data []byte) error
	Delete(ctx context.Context, key string) error
}

type RecoveryRepository interface {
	FindByOwner(ctx context.Context, ownerID uuid.UUID) (*backup.Recovery, error)
	FindUnfinished(ctx context.Context) ([]*backup.Recovery, error)
	Empty(ctx context.Context, ownerID uuid.UUID) (bool, error)
	Save(ctx context.Context, r *backup.Recovery) error
	Load(ctx context.Context, r *backup.Recovery, tables map[string][]json.RawMessage) error
}

type SecretBox interface {
	Seal(ownerID uuid.UUID, secret backup.Secret) ([]byte, error)
	Open(ownerID uuid.UUID, sealed []byte) (backup.Secret, error)
}

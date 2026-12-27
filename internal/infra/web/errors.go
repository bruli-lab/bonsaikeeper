package web

import (
	"errors"
	"net/http"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
)

var errUnexpectedResult = errors.New("unexpected query result")

type errorTarget interface {
	setError(message string)
}

func (f *authForm) setError(message string) {
	f.Error = message
}

var formErrors = []struct {
	err error
	key string
}{
	{err: user.ErrInvalidEmail, key: "error.invalid_email"},
	{err: user.ErrInvalidName, key: "error.invalid_name"},
	{err: user.ErrInvalidTimezone, key: "error.invalid_timezone"},
	{err: user.ErrInvalidTopic, key: "error.invalid_topic"},
	{err: user.ErrInvalidReminderTime, key: "error.invalid_reminder_time"},
	{err: alert.ErrInvalidThresholds, key: "error.alert_thresholds"},
	{err: user.ErrInvalidCredentials, key: "error.invalid_credentials"},
	{err: user.ErrEmailInUse, key: "error.email_in_use"},
	{err: user.ErrRegistrationClosed, key: "error.registration_closed"},
	{err: species.ErrInvalidScientificName, key: "error.species.scientific_name"},
	{err: species.ErrInvalidName, key: "error.species.name"},
	{err: species.ErrInvalidFamily, key: "error.species.family"},
	{err: species.ErrInvalidGroup, key: "error.species.group"},
	{err: species.ErrInvalidFoliage, key: "error.species.foliage"},
	{err: species.ErrScientificNameInUse, key: "error.species.scientific_name_in_use"},
	{err: species.ErrInUse, key: "error.species.in_use"},
	{err: product.ErrInvalidName, key: "error.product.name"},
	{err: product.ErrInvalidBrand, key: "error.product.brand"},
	{err: product.ErrInvalidType, key: "error.product.type"},
	{err: product.ErrInvalidComposition, key: "error.product.composition"},
	{err: product.ErrInvalidDescription, key: "error.product.description"},
	{err: product.ErrInvalidDose, key: "error.product.dose"},
	{err: product.ErrInvalidMethods, key: "error.product.methods"},
	{err: product.ErrInvalidRotation, key: "error.product.rotation"},
	{err: product.ErrInvalidYearlyLimit, key: "error.product.yearly_limit"},
	{err: product.ErrNameInUse, key: "error.product.name_in_use"},
	{err: product.ErrInUse, key: "error.product.in_use"},
	{err: product.ErrNotFound, key: "error.product.unknown"},
	{err: tree.ErrInvalidName, key: "error.tree.name"},
	{err: tree.ErrInvalidSpecies, key: "error.tree.species"},
	{err: tree.ErrInvalidAcquiredOn, key: "error.tree.acquired_on"},
	{err: tree.ErrInvalidSource, key: "error.tree.source"},
	{err: tree.ErrInvalidStatus, key: "error.tree.status"},
	{err: tree.ErrInvalidNotes, key: "error.tree.notes"},
	{err: care.ErrInvalidProduct, key: "error.application.product"},
	{err: care.ErrDuplicateProduct, key: "error.application.duplicate_product"},
	{err: care.ErrTooManyProducts, key: "error.application.too_many_products"},
	{err: care.ErrInvalidRate, key: "error.application.rate"},
	{err: care.ErrInvalidDosing, key: "error.application.dosing"},
	{err: care.ErrInvalidAppliedOn, key: "error.application.applied_on"},
	{err: care.ErrInvalidMethod, key: "error.application.method"},
	{err: care.ErrInvalidDose, key: "error.application.dose"},
	{err: care.ErrInvalidNotes, key: "error.application.notes"},
	{err: care.ErrInvalidSpecies, key: "error.application.species"},
	{err: care.ErrNoTrees, key: "error.application.no_trees"},
	{err: care.ErrInvalidTrees, key: "error.application.trees"},
	{err: care.ErrInvalidRepeat, key: "error.schedule.repeat"},
	{err: care.ErrInvalidRepeatEnd, key: "error.schedule.repeat_end"},
	{err: care.ErrInvalidNextOn, key: "error.schedule.next_on"},
	{err: care.ErrInvalidAmount, key: "error.application.amount"},
	{err: care.ErrInvalidPlanName, key: "error.plan.name"},
	{err: care.ErrInvalidPrepDay, key: "error.plan.prep_day"},
	{err: care.ErrInvalidWeek, key: "error.plan.week"},
	{err: care.ErrNoWeeks, key: "error.plan.no_weeks"},
	{err: care.ErrWeekNotPending, key: "error.plan.week_not_pending"},
	{err: health.ErrInvalidTrees, key: "error.health.trees"},
	{err: health.ErrInvalidNoticedOn, key: "error.health.noticed_on"},
	{err: health.ErrInvalidSymptoms, key: "error.health.symptoms"},
	{err: health.ErrInvalidParts, key: "error.health.parts"},
	{err: health.ErrInvalidKind, key: "error.health.kind"},
	{err: health.ErrInvalidCertainty, key: "error.health.certainty"},
	{err: health.ErrInvalidProblemName, key: "error.health.problem_name"},
	{err: health.ErrInvalidDiagnosis, key: "error.health.diagnosis"},
	{err: health.ErrInvalidTrend, key: "error.health.trend"},
	{err: health.ErrInvalidNotes, key: "error.health.notes"},
	{err: health.ErrEmptyObservation, key: "error.health.empty_observation"},
	{err: health.ErrInvalidObservedOn, key: "error.health.observed_on"},
	{err: health.ErrInvalidClosedOn, key: "error.health.closed_on"},
	{err: health.ErrInvalidResult, key: "error.health.result"},
	{err: health.ErrMissingResult, key: "error.health.missing_result"},
	{err: health.ErrInvalidLessons, key: "error.health.lessons"},
	{err: health.ErrTreeNotInCase, key: "error.health.tree_not_in_case"},
	{err: health.ErrProblemNotFound, key: "error.health.problem_unknown"},
	{err: health.ErrSuggestionDisabled, key: "error.health.suggestion_disabled"},
	{err: health.ErrNoCasePhotos, key: "error.health.suggestion_photos"},
	{err: health.ErrSuggestionLimit, key: "error.health.suggestion_limit"},
	{err: health.ErrSuggestionRefused, key: "error.health.suggestion_refused"},
	{err: health.ErrSuggestionFailed, key: "error.health.suggestion_failed"},
	{err: health.ErrInvalidSuggestionContext, key: "error.health.suggestion_context"},
	{err: health.ErrSuggestionUpToDate, key: "error.health.suggestion_up_to_date"},
	{err: health.ErrInvalidSigns, key: "error.problem.signs"},
	{err: health.ErrInvalidAdvice, key: "error.problem.advice"},
	{err: health.ErrProblemNameInUse, key: "error.problem.name_in_use"},
	{err: health.ErrProblemInUse, key: "error.problem.in_use"},
	{err: work.ErrInvalidTree, key: "error.work.tree"},
	{err: work.ErrNoTrees, key: "error.work.no_trees"},
	{err: work.ErrTreeNotPlanned, key: "error.work.tree_not_planned"},
	{err: work.ErrInactiveTree, key: "error.work.inactive_tree"},
	{err: work.ErrInvalidKind, key: "error.work.kind"},
	{err: work.ErrInvalidDoneOn, key: "error.work.done_on"},
	{err: work.ErrInvalidDueOn, key: "error.work.due_on"},
	{err: work.ErrInvalidNotes, key: "error.work.notes"},
	{err: work.ErrMissingNotes, key: "error.work.missing_notes"},
	{err: work.ErrTemplateNotForTree, key: "error.work.template_species"},
	{err: rule.ErrInvalidTrigger, key: "error.rule.trigger"},
	{err: rule.ErrInvalidTitle, key: "error.rule.title"},
	{err: rule.ErrInvalidMonths, key: "error.rule.months"},
	{err: rule.ErrNoSpecies, key: "error.application.species"},
	{err: rule.ErrInvalidReplaced, key: "error.rule.replaces"},
	{err: care.ErrCannotSkip, key: "error.rule.cannot_skip"},
	{err: rule.ErrMissingNotes, key: "error.rule.missing_notes"},
	{err: memo.ErrInvalidTitle, key: "error.memo.title"},
	{err: memo.ErrInvalidNotes, key: "error.memo.notes"},
	{err: memo.ErrInvalidTree, key: "error.work.tree"},
	{err: memo.ErrInactiveTree, key: "error.work.inactive_tree"},
	{err: memo.ErrInvalidDueOn, key: "error.memo.due_on"},
	{err: memo.ErrInvalidDoneOn, key: "error.work.done_on"},
	{err: memo.ErrNoCaseTrees, key: "error.memo.case_trees"},
	{err: care.ErrReminderOutdated, key: "error.memo.outdated"},
	{err: backup.ErrInvalidEndpoint, key: "error.backup.endpoint"},
	{err: backup.ErrInvalidRegion, key: "error.backup.region"},
	{err: backup.ErrInvalidBucket, key: "error.backup.bucket"},
	{err: backup.ErrInvalidFolder, key: "error.backup.folder"},
	{err: backup.ErrInvalidAccessKey, key: "error.backup.access_key"},
	{err: backup.ErrInvalidSecret, key: "error.backup.secret"},
	{err: backup.ErrInvalidFrequency, key: "error.backup.frequency"},
	{err: backup.ErrSamePlace, key: "error.backup.same_place"},
	{err: backup.ErrUnreachable, key: "backup.reason.failed"},
	{err: backup.ErrDenied, key: "backup.reason.failed"},
	{err: backup.ErrBucketNotFound, key: "backup.reason.failed"},
	{err: backup.ErrRejected, key: "backup.reason.failed"},
	{err: backup.ErrSecretUnusable, key: "backup.reason.secret"},
	{err: backup.ErrNotFound, key: "backup.reason.settings"},
	{err: backup.ErrFileNotFound, key: "backup.reason.copy"},
	{err: backup.ErrCopyNotFound, key: "backup.reason.copy"},
	{err: backup.ErrInvalidCopy, key: "backup.reason.invalid"},
	{err: backup.ErrNewerCopy, key: "backup.reason.newer"},
	{err: backup.ErrNotEmpty, key: "backup.reason.not_empty"},
	{err: photo.ErrInvalidImage, key: "error.photo.invalid"},
	{err: photo.ErrUnsupportedFormat, key: "error.photo.format"},
	{err: photo.ErrTooDemanding, key: "error.photo.demanding"},
	{err: photo.ErrInvalidCaption, key: "error.photo.caption"},
	{err: photo.ErrInvalidTakenOn, key: "error.photo.taken_on"},
}

func formErrorMessage(localizer i18n.Localizer, err error) (string, bool) {
	if errors.Is(err, user.ErrInvalidPassword) {
		return passwordError(localizer), true
	}
	var tooConcentrated care.TooConcentratedError
	if errors.As(err, &tooConcentrated) {
		key := "error.application.too_concentrated"
		if tooConcentrated.Separately {
			key = "error.application.too_concentrated_separately"
		}
		return localizer.T(key, localizer.Num(tooConcentrated.MaxRate), localizer.Num(tooConcentrated.Rate)), true
	}
	var overflow care.BottleOverflowError
	if errors.As(err, &overflow) {
		return localizer.T("error.application.bottle_overflow", localizer.Num(overflow.LiquidMl), localizer.Num(overflow.BottleMl)), true
	}
	var taken care.WeekTakenError
	if errors.As(err, &taken) {
		return localizer.T("error.plan.week_taken", taken.Week), true
	}
	for _, known := range formErrors {
		if errors.Is(err, known.err) {
			return localizer.T(known.key), true
		}
	}
	return "", false
}

func passwordError(localizer i18n.Localizer) string {
	return localizer.T("error.invalid_password", user.MinPasswordLength, user.MaxPasswordLength)
}

func passwordHint(localizer i18n.Localizer) string {
	return localizer.T("field.password_hint", user.MinPasswordLength, user.MaxPasswordLength)
}

func (a *server) formError(w http.ResponseWriter, r *http.Request, err error, target errorTarget, rerender func(status int)) {
	message, ok := formErrorMessage(localizerFrom(r.Context()), err)
	if !ok {
		a.fail(w, r, "Error handling form", err)
		return
	}
	target.setError(message)
	rerender(http.StatusUnprocessableEntity)
}

func (a *server) fail(w http.ResponseWriter, r *http.Request, msg string, err error) {
	a.opts.Log.ErrorContext(r.Context(), msg, "path", r.URL.Path, "err", err)
	a.render(w, r, http.StatusInternalServerError, &view{Template: "error.html", TitleKey: "error.unexpected.title"})
}

package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	scheduleID    = uuid.MustParse("a0a0a0a0-0000-4000-8000-000000000001")
	otherSchedule = uuid.MustParse("a0a0a0a0-0000-4000-8000-000000000002")
	validSchedule = app.ScheduleInput{
		Products: []app.ProductDoseInput{{ProductID: soapID, Dose: " 5 ml/L "}, {ProductID: calciumID}}, Method: "spray", Notes: "", NextOn: "2026-12-12",
		Repeat: app.RepeatInput{Unit: "week", Every: 2},
	}
)

func withScheduleInput(change func(in *app.ScheduleInput)) app.ScheduleInput {
	in := validSchedule
	in.Products = slices.Clone(in.Products)
	change(&in)
	return in
}

func storedSchedule() *care.Schedule {
	return fixtures.ScheduleBuilder{
		ID: &scheduleID, OwnerID: &careOwnerID, ProductID: &calciumID, SpeciesIDs: new([]uuid.UUID{juniperID, oliveID}), NextOn: new("2026-11-28"),
	}.Build()
}

type scheduleErrs struct {
	careErrs
	find, write, list error
	stored            *care.Schedule
}

func newScheduleRepo(errs *scheduleErrs) *ScheduleRepositoryMock {
	return &ScheduleRepositoryMock{
		FindByIDFunc: func(_ context.Context, id uuid.UUID) (*care.Schedule, error) {
			if errs.find != nil {
				return nil, errs.find
			}
			s := errs.stored
			if s == nil {
				s = storedSchedule()
			}
			if s.ID() != id {
				return nil, care.ErrScheduleNotFound
			}
			return s, nil
		},
		FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*care.Schedule, error) {
			if errs.list != nil {
				return nil, errs.list
			}
			return []*care.Schedule{
				fixtures.ScheduleBuilder{ID: &otherSchedule, OwnerID: &careOwnerID, ProductID: &soapID, SpeciesIDs: new([]uuid.UUID{pineID}), Paused: new(true)}.Build(),
				storedSchedule(),
				fixtures.ScheduleBuilder{
					ID: new(uuid.New()), OwnerID: &careOwnerID, ProductID: &soapID, SpeciesIDs: new([]uuid.UUID{oliveID}),
					NextOn: new("2026-11-20"), PostponedTo: new("2026-12-02"),
				}.Build(),
			}, nil
		},
		AddFunc:      func(context.Context, *care.Schedule) error { return errs.write },
		UpdateFunc:   func(context.Context, *care.Schedule) error { return errs.write },
		DeleteFunc:   func(context.Context, uuid.UUID) error { return errs.write },
		CompleteFunc: func(context.Context, *care.Schedule, *care.Application, bool) error { return errs.write },
	}
}

func TestCreateSchedule_Handle(t *testing.T) {
	t.Parallel()
	species := []uuid.UUID{juniperID}
	tests := []struct {
		name           string
		cmd            cqs.Command
		errs           scheduleErrs
		expectedErr    error
		expectedNextOn string
	}{
		{name: "an invalid command", cmd: app.LogApplicationCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{
			name: "no product", cmd: app.CreateScheduleCmd{Input: withScheduleInput(func(in *app.ScheduleInput) { in.Products = nil }), SpeciesIDs: species},
			expectedErr: care.ErrInvalidProduct,
		},
		{
			name: "an unknown method", cmd: app.CreateScheduleCmd{Input: withScheduleInput(func(in *app.ScheduleInput) { in.Method = "x" }), SpeciesIDs: species},
			expectedErr: care.ErrInvalidMethod,
		},
		{
			name:        "a too long dose",
			cmd:         app.CreateScheduleCmd{Input: withScheduleInput(func(in *app.ScheduleInput) { in.Products[1].Dose = string(make([]rune, 81)) }), SpeciesIDs: species},
			expectedErr: care.ErrInvalidDose,
		},
		{
			name: "invalid notes", cmd: app.CreateScheduleCmd{Input: withScheduleInput(func(in *app.ScheduleInput) { in.Notes = "a\x00" }), SpeciesIDs: species},
			expectedErr: care.ErrInvalidNotes,
		},
		{
			name: "an unknown repetition", cmd: app.CreateScheduleCmd{Input: withScheduleInput(func(in *app.ScheduleInput) { in.Repeat.Unit = "hour" }), SpeciesIDs: species},
			expectedErr: care.ErrInvalidRepeat,
		},
		{
			name: "no date", cmd: app.CreateScheduleCmd{Input: withScheduleInput(func(in *app.ScheduleInput) { in.NextOn = "" }), SpeciesIDs: species},
			expectedErr: care.ErrInvalidNextOn,
		},
		{name: "no species", cmd: app.CreateScheduleCmd{Input: validSchedule}, expectedErr: care.ErrInvalidSpecies},
		{
			name: "an unknown owner", cmd: app.CreateScheduleCmd{Input: validSchedule, SpeciesIDs: species},
			errs: scheduleErrs{careErrs: careErrs{user: user.ErrNotFound}}, expectedErr: user.ErrNotFound,
		},
		{
			name:        "a private product of another user",
			cmd:         app.CreateScheduleCmd{Input: withScheduleInput(func(in *app.ScheduleInput) { in.Products[1].ProductID = strangerProd }), SpeciesIDs: species},
			expectedErr: care.ErrInvalidProduct,
		},
		{name: "an invalid done date", cmd: app.CreateScheduleCmd{Input: validSchedule, SpeciesIDs: species, DoneOn: "yesterday"}, expectedErr: care.ErrInvalidAppliedOn},
		{name: "a failing write", cmd: app.CreateScheduleCmd{Input: validSchedule, SpeciesIDs: species}, errs: scheduleErrs{write: errTest}, expectedErr: errTest},
		{name: "valid data", cmd: app.CreateScheduleCmd{Input: validSchedule, SpeciesIDs: species}, expectedNextOn: "2026-12-12"},
		{
			name: "an invalid end date", expectedErr: care.ErrInvalidRepeatEnd,
			cmd: app.CreateScheduleCmd{Input: withScheduleInput(func(in *app.ScheduleInput) { in.Repeat.EndsOn = "soon" }), SpeciesIDs: species},
		},
		{
			name: "an end before the first date", expectedErr: care.ErrInvalidRepeatEnd,
			cmd: app.CreateScheduleCmd{Input: withScheduleInput(func(in *app.ScheduleInput) { in.Repeat.EndsOn = "2026-12-11" }), SpeciesIDs: species},
		},
		{
			name: "a custom repetition", expectedNextOn: "2026-12-12",
			cmd: app.CreateScheduleCmd{
				Input: withScheduleInput(func(in *app.ScheduleInput) {
					in.Repeat = app.RepeatInput{Unit: "week", Every: 1, Weekdays: []int{4, 1}, EndsOn: "2027-06-30"}
				}),
				SpeciesIDs: species,
			},
		},
		{
			name: "an application that repeats every month", expectedNextOn: "2027-01-01",
			cmd: app.CreateScheduleCmd{
				Input: withScheduleInput(func(in *app.ScheduleInput) {
					in.NextOn, in.Repeat = "2026-12-01", app.RepeatInput{Unit: "month", Every: 1}
				}),
				SpeciesIDs: species, DoneOn: "2026-12-01",
			},
		},
		{
			name: "a season every 4 weeks", expectedNextOn: "2026-12-12",
			cmd: app.CreateScheduleCmd{
				Input: withScheduleInput(func(in *app.ScheduleInput) {
					in.Repeat = app.RepeatInput{Unit: "week", Every: 4, SeasonEnd: "2027-02-06"}
				}),
				SpeciesIDs: species,
			},
		},
		{
			name: "an invalid season end", expectedErr: care.ErrInvalidRepeatEnd,
			cmd: app.CreateScheduleCmd{
				Input:      withScheduleInput(func(in *app.ScheduleInput) { in.Repeat = app.RepeatInput{Unit: "week", Every: 4, SeasonEnd: "-"} }),
				SpeciesIDs: species,
			},
		},
		{
			name: "an application done once",
			cmd: app.CreateScheduleCmd{
				Input:      withScheduleInput(func(in *app.ScheduleInput) { in.NextOn, in.Repeat = "2026-12-01", app.RepeatInput{Unit: "once"} }),
				SpeciesIDs: species, DoneOn: "2026-12-01",
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			cmd := tt.cmd
			if c, ok := cmd.(app.CreateScheduleCmd); ok {
				c.ID, c.OwnerID, c.At = scheduleID, careOwnerID, now
				cmd = c
			}
			deps := newCareDeps(&tt.errs.careErrs)
			schedules := newScheduleRepo(&tt.errs)

			_, err := app.NewCreateSchedule(deps.users, deps.products, deps.trees, newHealthDeps(&healthErrs{}).cases, schedules, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if !errors.Is(tt.expectedErr, errTest) {
					require.Empty(t, schedules.AddCalls())
				}
				return
			}
			require.NoError(t, err)
			if tt.expectedNextOn == "" {
				require.Empty(t, schedules.AddCalls())
				return
			}
			require.Len(t, schedules.AddCalls(), 1)
			saved := schedules.AddCalls()[0].S
			require.Equal(t, scheduleID, saved.ID())
			require.Equal(t, careOwnerID, saved.OwnerID())
			require.Equal(t, []care.ProductDose{fixtures.ProductDose(soapID, "5 ml/L"), fixtures.ProductDose(calciumID, "")}, saved.Plan().Products)
			require.Equal(t, species, saved.SpeciesIDs())
			require.Equal(t, tt.expectedNextOn, saved.NextOn().String())
			require.Equal(t, "Europe/Madrid", saved.CreatedAt().Location().String())
			if tt.name == "a custom repetition" {
				require.Equal(t, []time.Weekday{time.Monday, time.Thursday}, saved.Repeat().Weekdays(saved.StartOn()))
				require.Equal(t, "2027-06-30", saved.Repeat().EndsOn().String())
			}
			if tt.name == "a season every 4 weeks" {
				require.Equal(t, "02-06", saved.Repeat().SeasonEnd().String())
				require.Empty(t, saved.Repeat().Weekdays(saved.StartOn()))
			}
		})
	}
}

func TestUpdateSchedule_Handle(t *testing.T) {
	t.Parallel()
	species := []uuid.UUID{oliveID}
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        scheduleErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: app.LogApplicationCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an unknown schedule", cmd: app.UpdateScheduleCmd{ID: uuid.New(), Input: validSchedule, SpeciesIDs: species}, expectedErr: care.ErrScheduleNotFound},
		{
			name: "a failing lookup", cmd: app.UpdateScheduleCmd{ID: scheduleID, Input: validSchedule, SpeciesIDs: species},
			errs: scheduleErrs{find: errTest}, expectedErr: errTest,
		},
		{
			name: "a schedule of another user", cmd: app.UpdateScheduleCmd{ID: scheduleID, Input: validSchedule, SpeciesIDs: species},
			errs: scheduleErrs{stored: fixtures.ScheduleBuilder{ID: &scheduleID, OwnerID: new(uuid.New())}.Build()}, expectedErr: care.ErrScheduleNotFound,
		},
		{
			name: "an invalid input",
			cmd: app.UpdateScheduleCmd{
				ID: scheduleID, Input: withScheduleInput(func(in *app.ScheduleInput) { in.Repeat.Every = 0 }), SpeciesIDs: species,
			},
			expectedErr: care.ErrInvalidRepeat,
		},
		{name: "no species", cmd: app.UpdateScheduleCmd{ID: scheduleID, Input: validSchedule}, expectedErr: care.ErrInvalidSpecies},
		{
			name: "a failing write", cmd: app.UpdateScheduleCmd{ID: scheduleID, Input: validSchedule, SpeciesIDs: species},
			errs: scheduleErrs{write: errTest}, expectedErr: errTest,
		},
		{name: "valid data", cmd: app.UpdateScheduleCmd{ID: scheduleID, Input: validSchedule, SpeciesIDs: species}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			cmd := tt.cmd
			if c, ok := cmd.(app.UpdateScheduleCmd); ok {
				c.OwnerID, c.At = careOwnerID, now
				cmd = c
			}
			deps := newCareDeps(&tt.errs.careErrs)
			schedules := newScheduleRepo(&tt.errs)

			_, err := app.NewUpdateSchedule(deps.users, deps.products, deps.trees, newHealthDeps(&healthErrs{}).cases, schedules, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, schedules.UpdateCalls(), 1)
			saved := schedules.UpdateCalls()[0].S
			require.Equal(t, []uuid.UUID{soapID, calciumID}, care.ProductIDs(saved.Plan().Products))
			require.Equal(t, species, saved.SpeciesIDs())
			require.Equal(t, "2026-12-12", saved.DueOn().String())
		})
	}
}

func TestDoSchedule_Handle(t *testing.T) {
	t.Parallel()
	applicationID := uuid.New()
	tests := []struct {
		name             string
		cmd              cqs.Command
		errs             scheduleErrs
		expectedErr      error
		expectedFinished bool
		expectedNextOn   string
		expectedTrees    []uuid.UUID
	}{
		{name: "an invalid command", cmd: app.LogApplicationCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{
			name: "some of the trees", cmd: app.DoScheduleCmd{ID: scheduleID, DoneOn: "2026-12-01", TreeIDs: []uuid.UUID{balconyOlive, smallJuniper}},
			expectedNextOn: "2026-12-12", expectedTrees: []uuid.UUID{smallJuniper, balconyOlive},
		},
		{name: "no tree", cmd: app.DoScheduleCmd{ID: scheduleID, DoneOn: "2026-12-01", TreeIDs: []uuid.UUID{}}, expectedErr: care.ErrInvalidTrees},
		{
			name: "a tree that is not active", cmd: app.DoScheduleCmd{ID: scheduleID, DoneOn: "2026-12-01", TreeIDs: []uuid.UUID{bigJuniper, uuid.New()}},
			expectedErr: care.ErrInvalidTrees,
		},
		{name: "an unknown schedule", cmd: app.DoScheduleCmd{ID: uuid.New(), DoneOn: "2026-12-01"}, expectedErr: care.ErrScheduleNotFound},
		{name: "an invalid date", cmd: app.DoScheduleCmd{ID: scheduleID, DoneOn: "1/12/2026"}, expectedErr: care.ErrInvalidAppliedOn},
		{
			name: "an unknown owner", cmd: app.DoScheduleCmd{ID: scheduleID, DoneOn: "2026-12-01"},
			errs: scheduleErrs{careErrs: careErrs{user: user.ErrNotFound}}, expectedErr: user.ErrNotFound,
		},
		{
			name: "a failing tree lookup", cmd: app.DoScheduleCmd{ID: scheduleID, DoneOn: "2026-12-01"},
			errs: scheduleErrs{careErrs: careErrs{trees: errTest}}, expectedErr: errTest,
		},
		{
			name: "a species without active trees", cmd: app.DoScheduleCmd{ID: scheduleID, DoneOn: "2026-12-01"},
			errs:        scheduleErrs{stored: fixtures.ScheduleBuilder{ID: &scheduleID, OwnerID: &careOwnerID, SpeciesIDs: new([]uuid.UUID{pineID})}.Build()},
			expectedErr: care.ErrNoTrees,
		},
		{name: "a failing write", cmd: app.DoScheduleCmd{ID: scheduleID, DoneOn: "2026-12-01"}, errs: scheduleErrs{write: errTest}, expectedErr: errTest},
		{name: "a repeating schedule done late", cmd: app.DoScheduleCmd{ID: scheduleID, DoneOn: "2026-12-01"}, expectedNextOn: "2026-12-12"},
		{
			name: "a reminder for an occurrence already done", cmd: app.DoScheduleCmd{ID: scheduleID, ExpectedDueOn: "2026-11-14"},
			expectedErr: care.ErrReminderOutdated,
		},
		{name: "a reminder of the due occurrence", cmd: app.DoScheduleCmd{ID: scheduleID, ExpectedDueOn: "2026-11-28"}, expectedNextOn: "2026-12-12"},
		{
			name: "a one-off schedule", cmd: app.DoScheduleCmd{ID: scheduleID, DoneOn: "2026-11-30"}, expectedFinished: true, expectedNextOn: "2026-11-28",
			errs: scheduleErrs{stored: fixtures.ScheduleBuilder{
				ID: &scheduleID, OwnerID: &careOwnerID, ProductID: &calciumID, SpeciesIDs: new([]uuid.UUID{juniperID, oliveID}), NextOn: new("2026-11-28"),
				Repeat: new(fixtures.MustRepeat("once", 0)),
			}.Build()},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			cmd := tt.cmd
			if c, ok := cmd.(app.DoScheduleCmd); ok {
				c.OwnerID, c.ApplicationID, c.At = careOwnerID, applicationID, now
				cmd = c
			}
			deps := newCareDeps(&tt.errs.careErrs)
			schedules := newScheduleRepo(&tt.errs)

			_, err := app.NewDoSchedule(deps.users, deps.trees, schedules, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if !errors.Is(tt.expectedErr, errTest) {
					require.Empty(t, schedules.CompleteCalls())
				}
				return
			}
			require.NoError(t, err)
			require.Len(t, schedules.CompleteCalls(), 1)
			call := schedules.CompleteCalls()[0]
			require.Equal(t, tt.expectedFinished, call.Finished)
			require.Equal(t, tt.expectedNextOn, call.S.NextOn().String())
			d := call.A.Details()
			require.Equal(t, applicationID, call.A.ID())
			require.Equal(t, []uuid.UUID{calciumID}, care.ProductIDs(d.Products))
			require.Equal(t, product.Spray, d.Method)
			expectedOn := cmd.(app.DoScheduleCmd).DoneOn
			if expectedOn == "" {
				expectedOn = "2026-12-01"
			}
			require.Equal(t, expectedOn, d.AppliedOn.String())
			require.Equal(t, []uuid.UUID{juniperID, oliveID}, call.A.SpeciesIDs())
			expectedTrees := tt.expectedTrees
			if expectedTrees == nil {
				expectedTrees = []uuid.UUID{bigJuniper, smallJuniper, balconyOlive}
			}
			require.Equal(t, expectedTrees, call.A.TreeIDs())
		})
	}
}

func TestPostponeSchedule_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cmd           cqs.Command
		errs          scheduleErrs
		expectedErr   error
		expectedDueOn string
	}{
		{name: "an invalid command", cmd: app.LogApplicationCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an unknown schedule", cmd: app.PostponeScheduleCmd{ID: uuid.New(), To: "2026-12-03"}, expectedErr: care.ErrScheduleNotFound},
		{name: "an invalid date", cmd: app.PostponeScheduleCmd{ID: scheduleID, To: "soon"}, expectedErr: care.ErrInvalidNextOn},
		{name: "a date before today", cmd: app.PostponeScheduleCmd{ID: scheduleID, To: "2026-11-30"}, expectedErr: care.ErrInvalidNextOn},
		{
			name: "an unknown owner", cmd: app.PostponeScheduleCmd{ID: scheduleID, To: "2026-12-03"},
			errs: scheduleErrs{careErrs: careErrs{user: user.ErrNotFound}}, expectedErr: user.ErrNotFound,
		},
		{name: "a failing write", cmd: app.PostponeScheduleCmd{ID: scheduleID, To: "2026-12-03"}, errs: scheduleErrs{write: errTest}, expectedErr: errTest},
		{name: "a later date", cmd: app.PostponeScheduleCmd{ID: scheduleID, To: "2026-12-03"}, expectedDueOn: "2026-12-03"},
		{
			name: "a reminder for an occurrence already moved", cmd: app.PostponeScheduleCmd{ID: scheduleID, ExpectedDueOn: "2026-12-02"},
			expectedErr: care.ErrReminderOutdated,
		},
		{name: "a reminder without date", cmd: app.PostponeScheduleCmd{ID: scheduleID, ExpectedDueOn: "2026-11-28"}, expectedDueOn: "2026-12-02"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			cmd := tt.cmd
			if c, ok := cmd.(app.PostponeScheduleCmd); ok {
				c.OwnerID, c.At = careOwnerID, now
				cmd = c
			}
			deps := newCareDeps(&tt.errs.careErrs)
			schedules := newScheduleRepo(&tt.errs)

			_, err := app.NewPostponeSchedule(deps.users, schedules, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			saved := schedules.UpdateCalls()[0].S
			require.Equal(t, tt.expectedDueOn, saved.DueOn().String())
			require.Equal(t, "2026-11-28", saved.NextOn().String())
		})
	}
}

func TestPauseAndDeleteSchedule_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        scheduleErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: app.LogApplicationCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an unknown schedule to pause", cmd: app.PauseScheduleCmd{ID: uuid.New(), OwnerID: careOwnerID}, expectedErr: care.ErrScheduleNotFound},
		{name: "a schedule of another user to delete", cmd: app.DeleteScheduleCmd{ID: scheduleID, OwnerID: uuid.New()}, expectedErr: care.ErrScheduleNotFound},
		{
			name: "a failing pause", cmd: app.PauseScheduleCmd{ID: scheduleID, OwnerID: careOwnerID, Paused: true},
			errs: scheduleErrs{write: errTest}, expectedErr: errTest,
		},
		{name: "a failing delete", cmd: app.DeleteScheduleCmd{ID: scheduleID, OwnerID: careOwnerID}, errs: scheduleErrs{write: errTest}, expectedErr: errTest},
		{name: "a schedule to pause", cmd: app.PauseScheduleCmd{ID: scheduleID, OwnerID: careOwnerID, Paused: true, At: now}},
		{name: "a schedule to delete", cmd: app.DeleteScheduleCmd{ID: scheduleID, OwnerID: careOwnerID}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			schedules := newScheduleRepo(&tt.errs)
			var handler cqs.CommandHandler = app.NewPauseSchedule(schedules, tracer())
			if _, ok := tt.cmd.(app.DeleteScheduleCmd); ok {
				handler = app.NewDeleteSchedule(schedules, tracer())
			}

			_, err := handler.Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			if _, ok := tt.cmd.(app.DeleteScheduleCmd); ok {
				require.Equal(t, scheduleID, schedules.DeleteCalls()[0].ID)
				return
			}
			require.True(t, schedules.UpdateCalls()[0].S.Paused())
		})
	}
}

func TestListSchedules_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		query            cqs.Query
		errs             scheduleErrs
		expectedErr      error
		expectedProducts []string
		expectedDueOn    []string
	}{
		{name: "an invalid query", query: app.FindApplicationQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing list", query: app.ListSchedulesQuery{}, errs: scheduleErrs{list: errTest}, expectedErr: errTest},
		{name: "a failing name lookup", query: app.ListSchedulesQuery{}, errs: scheduleErrs{careErrs: careErrs{species: errTest}}, expectedErr: errTest},
		{
			name: "every schedule", query: app.ListSchedulesQuery{}, expectedProducts: []string{"Calci", "Sabó potàssic", "Sabó potàssic"},
			expectedDueOn: []string{"2026-11-28", "2026-12-02", "2026-12-05"},
		},
		{
			name: "the schedules of a product", query: app.ListSchedulesQuery{ProductID: calciumID},
			expectedProducts: []string{"Calci"}, expectedDueOn: []string{"2026-11-28"},
		},
		{
			name: "the schedules of a species", query: app.ListSchedulesQuery{SpeciesID: oliveID}, expectedProducts: []string{"Calci", "Sabó potàssic"},
			expectedDueOn: []string{"2026-11-28", "2026-12-02"},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			query := tt.query
			if q, ok := query.(app.ListSchedulesQuery); ok {
				q.OwnerID, q.Locale = careOwnerID, "ca"
				query = q
			}
			deps := newCareDeps(&tt.errs.careErrs)

			result, err := app.NewListSchedules(deps.species, deps.products, deps.trees, newScheduleRepo(&tt.errs), tracer()).Handle(t.Context(), query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			views, ok := result.([]app.ScheduleView)
			require.True(t, ok)
			var products, dueOn []string
			for _, v := range views {
				products, dueOn = append(products, v.Products.Names()), append(dueOn, v.DueOn)
			}
			require.Equal(t, tt.expectedProducts, products)
			require.Equal(t, tt.expectedDueOn, dueOn)
		})
	}
}

func TestFindSchedule_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		query        cqs.Query
		errs         scheduleErrs
		expectedErr  error
		expectedView app.ScheduleView
	}{
		{name: "an invalid query", query: app.FindApplicationQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an unknown schedule", query: app.FindScheduleQuery{ID: uuid.New()}, expectedErr: care.ErrScheduleNotFound},
		{name: "a failing name lookup", query: app.FindScheduleQuery{ID: scheduleID}, errs: scheduleErrs{careErrs: careErrs{trees: errTest}}, expectedErr: errTest},
		{
			name: "a schedule", query: app.FindScheduleQuery{ID: scheduleID},
			expectedView: app.ScheduleView{
				ID: scheduleID, Products: app.ProductDoses{{ID: calciumID, Name: "Calci", Type: "fertilizer", Dose: "3 ml/L"}},
				Method: "spray", Notes: "In the evening, without wind.",
				Species: []app.NamedRef{{ID: juniperID, Name: "Savina"}, {ID: oliveID, Name: "Ullastre"}},
				Trees:   []app.NamedRef{{ID: bigJuniper, Name: "Savina gran"}, {ID: smallJuniper, Name: "Savina petita"}, {ID: balconyOlive, Name: "Ullastre del balcó"}},
				TreeGroups: []app.TreeGroup{
					{Species: app.NamedRef{ID: juniperID, Name: "Savina"}, Trees: []app.NamedRef{{ID: bigJuniper, Name: "Savina gran"}, {ID: smallJuniper, Name: "Savina petita"}}},
					{Species: app.NamedRef{ID: oliveID, Name: "Ullastre"}, Trees: []app.NamedRef{{ID: balconyOlive, Name: "Ullastre del balcó"}}},
				},
				Unit: "week", Every: 2, Weekdays: []int{6}, StartOn: "2026-11-28", NextOn: "2026-11-28", DueOn: "2026-11-28",
				Upcoming: []string{"2026-11-28", "2026-12-12", "2026-12-26", "2027-01-09", "2027-01-23", "2027-02-06", "2027-02-20", "2027-03-06"},
			},
		},
		{
			name: "a schedule with a season", query: app.FindScheduleQuery{ID: scheduleID},
			errs: scheduleErrs{stored: fixtures.ScheduleBuilder{
				ID: &scheduleID, OwnerID: &careOwnerID, ProductID: &calciumID, SpeciesIDs: new([]uuid.UUID{juniperID, oliveID}),
				StartOn: new("2026-04-24"), NextOn: new("2027-04-24"),
				Repeat: new(fixtures.MustSeasonRepeat("week", 4, "06-19")),
			}.Build()},
			expectedView: app.ScheduleView{
				ID: scheduleID, Products: app.ProductDoses{{ID: calciumID, Name: "Calci", Type: "fertilizer", Dose: "3 ml/L"}},
				Method: "spray", Notes: "In the evening, without wind.",
				Species: []app.NamedRef{{ID: juniperID, Name: "Savina"}, {ID: oliveID, Name: "Ullastre"}},
				Trees:   []app.NamedRef{{ID: bigJuniper, Name: "Savina gran"}, {ID: smallJuniper, Name: "Savina petita"}, {ID: balconyOlive, Name: "Ullastre del balcó"}},
				TreeGroups: []app.TreeGroup{
					{Species: app.NamedRef{ID: juniperID, Name: "Savina"}, Trees: []app.NamedRef{{ID: bigJuniper, Name: "Savina gran"}, {ID: smallJuniper, Name: "Savina petita"}}},
					{Species: app.NamedRef{ID: oliveID, Name: "Ullastre"}, Trees: []app.NamedRef{{ID: balconyOlive, Name: "Ullastre del balcó"}}},
				},
				Unit: "week", Every: 4, SeasonEnd: "2027-06-19", StartOn: "2026-04-24", NextOn: "2027-04-24", DueOn: "2027-04-24",
				Upcoming: []string{"2027-04-24", "2027-05-22", "2027-06-19", "2028-04-24", "2028-05-22", "2028-06-19", "2029-04-24", "2029-05-22"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			query := tt.query
			if q, ok := query.(app.FindScheduleQuery); ok {
				q.OwnerID, q.Locale = careOwnerID, "ca"
				query = q
			}
			deps := newCareDeps(&tt.errs.careErrs)

			result, err := app.NewFindSchedule(deps.species, deps.products, deps.trees, newScheduleRepo(&tt.errs), tracer()).Handle(t.Context(), query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedView, result)
		})
	}
}

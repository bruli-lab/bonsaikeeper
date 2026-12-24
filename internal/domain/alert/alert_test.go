package alert_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	today   = date("2026-12-04")
	subject = uuid.MustParse("c0c0c0c0-0000-4000-8000-000000000001")
)

func date(value string) care.Date {
	d, err := care.ParseDate(value)
	if err != nil {
		panic(err)
	}
	return d
}

func kinds(alerts []alert.Alert) []alert.Kind {
	out := make([]alert.Kind, 0, len(alerts))
	for i := range alerts {
		out = append(out, alerts[i].Kind)
	}
	return out
}

func TestFind(t *testing.T) {
	t.Parallel()
	tree := func(since, lastCare, lastPhoto string) alert.TreeActivity {
		a := alert.TreeActivity{ID: subject, Name: "Ullastre", Since: date(since)}
		if lastCare != "" {
			a.LastCare = date(lastCare)
		}
		if lastPhoto != "" {
			a.LastPhoto = date(lastPhoto)
		}
		return a
	}
	tests := []struct {
		name          string
		facts         alert.Facts
		expected      []alert.Kind
		expectedSince string
	}{
		{
			name:     "reminders failing since last week",
			facts:    alert.Facts{Failures: []alert.ReminderFailure{{OwnerID: subject, Reason: alert.Rejected, Since: date("2026-11-27")}}},
			expected: []alert.Kind{alert.RemindersFailing}, expectedSince: "2026-11-27",
		},
		{name: "a task due tomorrow", facts: alert.Facts{Tasks: []alert.Task{{ID: subject, DueOn: date("2026-12-05")}}}},
		{
			name: "a task due today", facts: alert.Facts{Tasks: []alert.Task{{ID: subject, DueOn: today}}},
			expected: []alert.Kind{alert.TaskDue}, expectedSince: "2026-12-04",
		},
		{
			name: "a task due a week ago", facts: alert.Facts{Tasks: []alert.Task{{ID: subject, DueOn: date("2026-11-27")}}},
			expected: []alert.Kind{alert.TaskDue}, expectedSince: "2026-11-27",
		},
		{name: "a task postponed twice to tomorrow", facts: alert.Facts{Tasks: []alert.Task{{ID: subject, DueOn: date("2026-12-05"), Postponements: 2}}}},
		{
			name: "a task postponed 3 times to tomorrow", facts: alert.Facts{Tasks: []alert.Task{{ID: subject, DueOn: date("2026-12-05"), Postponements: 3}}},
			expected: []alert.Kind{alert.TaskPostponed}, expectedSince: "2026-12-05",
		},
		{
			name: "a task postponed 3 times and due today", facts: alert.Facts{Tasks: []alert.Task{{ID: subject, DueOn: today, Postponements: 3}}},
			expected: []alert.Kind{alert.TaskDue}, expectedSince: "2026-12-04",
		},
		{name: "a wire put on 3 months minus a day ago", facts: alert.Facts{Wirings: []alert.Wiring{{TreeID: subject, On: date("2026-09-05")}}}},
		{
			name: "a wire put on 3 months ago", facts: alert.Facts{Wirings: []alert.Wiring{{TreeID: subject, On: date("2026-09-04")}}},
			expected: []alert.Kind{alert.WireOn}, expectedSince: "2026-09-04",
		},
		{
			name:  "an open case with news 13 days ago and a pending step",
			facts: alert.Facts{Cases: []alert.OpenCase{{ID: subject, LastNews: date("2026-11-21"), Pending: true}}},
		},
		{
			name:     "an open case with news 14 days ago and a pending step",
			facts:    alert.Facts{Cases: []alert.OpenCase{{ID: subject, LastNews: date("2026-11-20"), Pending: true}}},
			expected: []alert.Kind{alert.CaseQuiet}, expectedSince: "2026-11-20",
		},
		{
			name:  "a new open case without any treatment yet",
			facts: alert.Facts{Cases: []alert.OpenCase{{ID: subject, LastNews: date("2026-12-01")}}},
		},
		{
			name:     "an open case whose treatment is over",
			facts:    alert.Facts{Cases: []alert.OpenCase{{ID: subject, LastNews: date("2026-12-01"), LastTreatment: date("2026-11-30")}}},
			expected: []alert.Kind{alert.CaseIdle}, expectedSince: "2026-11-30",
		},
		{name: "a tree cared for and photographed recently", facts: alert.Facts{Trees: []alert.TreeActivity{tree("2025-01-01", "2026-11-01", "2026-10-01")}}},
		{
			name: "a tree without care for 60 days", facts: alert.Facts{Trees: []alert.TreeActivity{tree("2025-01-01", "2026-10-05", "2026-10-01")}},
			expected: []alert.Kind{alert.TreeForgotten}, expectedSince: "2026-10-05",
		},
		{
			name: "a tree without photos for 6 months", facts: alert.Facts{Trees: []alert.TreeActivity{tree("2025-01-01", "2026-11-01", "2026-06-04")}},
			expected: []alert.Kind{alert.TreeNoPhoto}, expectedSince: "2026-06-04",
		},
		{name: "a pine with every usual work planned or declined", facts: alert.Facts{UsualWorks: []alert.UsualWorksToPlan{{TreeID: subject, Since: today}}}},
		{
			name: "a pine with two usual works to plan", facts: alert.Facts{UsualWorks: []alert.UsualWorksToPlan{{TreeID: subject, Since: date("2026-12-01"), Count: 2}}},
			expected: []alert.Kind{alert.UsualWorks}, expectedSince: "2026-12-01",
		},
		{name: "a tree added last week without care nor photos", facts: alert.Facts{Trees: []alert.TreeActivity{tree("2026-11-27", "", "")}}},
		{
			name: "a tree added long ago without care nor photos", facts: alert.Facts{Trees: []alert.TreeActivity{tree("2026-01-10", "", "")}},
			expected: []alert.Kind{alert.TreeForgotten, alert.TreeNoPhoto}, expectedSince: "2026-01-10",
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Find is called,
		then it returns the expected alerts`, func(t *testing.T) {
			t.Parallel()

			found := alert.Find(&tt.facts, today, alert.DefaultThresholds())

			require.ElementsMatch(t, tt.expected, kinds(found))
			for i := range found {
				require.Equal(t, subject, found[i].SubjectID)
				require.Equal(t, tt.expectedSince, found[i].Since.String())
			}
		})
	}

	t.Run(`Given facts for every kind of alert,
	when Find is called,
	then the alerts come in their order, the oldest first within a kind, and the fingerprint changes with the date`, func(t *testing.T) {
		t.Parallel()
		other := uuid.New()
		facts := alert.Facts{
			Trees:    []alert.TreeActivity{tree("2026-01-10", "", "")},
			Wirings:  []alert.Wiring{{TreeID: subject, On: date("2026-08-01")}},
			Cases:    []alert.OpenCase{{ID: subject, LastNews: date("2026-11-01"), LastTreatment: date("2026-11-01")}},
			Failures: []alert.ReminderFailure{{OwnerID: subject, Reason: alert.Unreachable, Since: today}},
			Backups:  []alert.BackupFailure{{OwnerID: subject, Reason: "denied", Since: today}},
			Tasks:    []alert.Task{{ID: subject, DueOn: today}, {ID: other, Work: true, DueOn: date("2026-11-30")}},
		}

		found := alert.Find(&facts, today, alert.DefaultThresholds())

		require.Equal(t, []alert.Kind{
			alert.RemindersFailing, alert.BackupFailing, alert.TaskDue, alert.TaskDue, alert.CaseQuiet,
			alert.CaseIdle, alert.WireOn, alert.TreeForgotten, alert.TreeNoPhoto,
		}, kinds(found))
		require.Equal(t, "unreachable", found[0].Name)
		require.Equal(t, "reminders_failing:"+subject.String()+":2026-12-04", found[0].Fingerprint())
		require.Equal(t, other, found[2].SubjectID)
		require.True(t, found[2].Work)
		require.Equal(t, "task_due:"+subject.String()+":2026-12-04", found[3].Fingerprint())
		postponed := found[3]
		postponed.Since = date("2026-12-05")
		require.NotEqual(t, found[3].Fingerprint(), postponed.Fingerprint())
	})
}

func TestFind_Postponements(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		task          alert.Task
		expectedCount int
	}{
		{name: "due and postponed twice", task: alert.Task{ID: subject, DueOn: today, Postponements: 2}},
		{name: "due and postponed 4 times", task: alert.Task{ID: subject, DueOn: today, Postponements: 4}, expectedCount: 4},
		{name: "not due and postponed 4 times", task: alert.Task{ID: subject, DueOn: date("2026-12-06"), Postponements: 4}, expectedCount: 4},
	}
	for _, tt := range tests {
		t.Run(`Given a task `+tt.name+`,
		when Find is called,
		then its only alert counts the postponements from the threshold on`, func(t *testing.T) {
			t.Parallel()

			found := alert.Find(&alert.Facts{Tasks: []alert.Task{tt.task}}, today, alert.DefaultThresholds())

			require.Len(t, found, 1)
			require.Equal(t, tt.expectedCount, found[0].Count)
		})
	}
}

func TestFind_Thresholds(t *testing.T) {
	t.Parallel()
	t.Run(`Given facts that raise no alert with the default thresholds,
	when Find is called with shorter ones,
	then every threshold is followed`, func(t *testing.T) {
		t.Parallel()
		facts := alert.Facts{
			Tasks:   []alert.Task{{ID: subject, DueOn: date("2026-12-06"), Postponements: 2}},
			Cases:   []alert.OpenCase{{ID: subject, LastNews: date("2026-11-27")}},
			Wirings: []alert.Wiring{{TreeID: subject, On: date("2026-11-04")}},
			Trees:   []alert.TreeActivity{{ID: subject, Since: date("2026-10-04"), LastCare: date("2026-11-04")}},
		}
		require.Empty(t, alert.Find(&facts, today, alert.DefaultThresholds()))

		found := alert.Find(&facts, today, alert.Thresholds{Postponements: 2, WireOnMonths: 1, CaseQuietDays: 7, TreeForgottenDays: 30, TreeNoPhotoMonths: 2})

		require.Equal(t, []alert.Kind{alert.TaskPostponed, alert.CaseQuiet, alert.WireOn, alert.TreeForgotten, alert.TreeNoPhoto}, kinds(found))
	})
}

func TestThresholds_Validate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		change      func(th *alert.Thresholds)
		expectedErr error
	}{
		{name: "the defaults", change: func(*alert.Thresholds) {}},
		{name: "the lowest values", change: func(th *alert.Thresholds) {
			*th = alert.Thresholds{Postponements: 2, WireOnMonths: 1, CaseQuietDays: 1, TreeForgottenDays: 1, TreeNoPhotoMonths: 1}
		}},
		{name: "the highest values", change: func(th *alert.Thresholds) {
			*th = alert.Thresholds{Postponements: 20, WireOnMonths: 24, CaseQuietDays: 365, TreeForgottenDays: 365, TreeNoPhotoMonths: 24}
		}},
		{name: "a single postponement", change: func(th *alert.Thresholds) { th.Postponements = 1 }, expectedErr: alert.ErrInvalidThresholds},
		{name: "too many postponements", change: func(th *alert.Thresholds) { th.Postponements = 21 }, expectedErr: alert.ErrInvalidThresholds},
		{name: "a wire for too many months", change: func(th *alert.Thresholds) { th.WireOnMonths = 25 }, expectedErr: alert.ErrInvalidThresholds},
		{name: "a case quiet for no days", change: func(th *alert.Thresholds) { th.CaseQuietDays = 0 }, expectedErr: alert.ErrInvalidThresholds},
		{name: "a tree forgotten for too long", change: func(th *alert.Thresholds) { th.TreeForgottenDays = 366 }, expectedErr: alert.ErrInvalidThresholds},
		{name: "negative months without photos", change: func(th *alert.Thresholds) { th.TreeNoPhotoMonths = -1 }, expectedErr: alert.ErrInvalidThresholds},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Validate method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			th := alert.DefaultThresholds()
			tt.change(&th)

			require.ErrorIs(t, th.Validate(), tt.expectedErr)
		})
	}
}

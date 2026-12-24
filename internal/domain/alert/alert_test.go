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
			Tasks:    []alert.Task{{ID: subject, DueOn: today}, {ID: other, Work: true, DueOn: date("2026-11-30")}},
		}

		found := alert.Find(&facts, today, alert.DefaultThresholds())

		require.Equal(t, []alert.Kind{
			alert.RemindersFailing, alert.TaskDue, alert.TaskDue, alert.CaseQuiet, alert.CaseIdle, alert.WireOn, alert.TreeForgotten, alert.TreeNoPhoto,
		}, kinds(found))
		require.Equal(t, "unreachable", found[0].Name)
		require.Equal(t, "reminders_failing:"+subject.String()+":2026-12-04", found[0].Fingerprint())
		require.Equal(t, other, found[1].SubjectID)
		require.True(t, found[1].Work)
		require.Equal(t, "task_due:"+subject.String()+":2026-12-04", found[2].Fingerprint())
		postponed := found[2]
		postponed.Since = date("2026-12-05")
		require.NotEqual(t, found[2].Fingerprint(), postponed.Fingerprint())
	})
}

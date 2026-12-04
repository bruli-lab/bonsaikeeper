package web_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestHandler_HomeCalendar(t *testing.T) {
	t.Parallel()
	t.Run(`Given an application done and a planned work this month,
	when the home page is requested,
	then its calendar shows both and moves between months on the home page`, func(t *testing.T) {
		t.Parallel()
		workID, applicationID := uuid.New(), uuid.New()
		e := newEnv(t, func(o *envOptions) {
			withDashboard(t)(o)
			o.calendar = []app.CalendarEntry{
				{On: dayFrom(t, 0), ApplicationID: applicationID, Products: app.ProductDoses{{Name: "Sulfatodyo"}}},
				{On: dayFrom(t, 0), Planned: true, WorkID: workID, WorkKind: "transplant", Tree: app.NamedRef{Name: "Pi"}},
			}
		})

		resp := e.get(t, "/", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<h2 id="calendar-title">Calendari</h2>`)
		require.Contains(t, resp.Body, `href="/applications/`+applicationID.String()+`"`)
		require.Contains(t, resp.Body, `href="/planned-works/`+workID.String()+`"`)
		require.Contains(t, resp.Body, "Trasplantament · Pi")
		today, err := time.Parse(time.DateOnly, dayFrom(t, 0))
		require.NoError(t, err)
		next := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
		require.Contains(t, resp.Body, `href="/?month=`+next.Format("2006-01")+`#calendar"`)
	})

	t.Run(`Given a month in the address,
	when the home page is requested,
	then its calendar shows that month`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withDashboard(t)).get(t, "/?month=2027-03", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<h2 id="calendar-month">Març de 2027</h2>`)
		require.Contains(t, resp.Body, `href="/?month=2027-02#calendar"`)
	})
}

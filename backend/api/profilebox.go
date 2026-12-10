package api

// The box on a profile that its owner fills with their own HTML and CSS, and
// reporting a profile.
//
// What they write is kept as it is and drawn in other people's browsers in a
// sandboxed frame (platform/src/lib/ProfileBox.svelte): no scripts, no forms,
// nothing loaded from other sites and no way out of the box, so it can't
// touch the page around it or the person viewing it. All it can do is look
// like something, which is why anyone can report it and admins can clear it.
// A report shows in the admin page, and Tickets, Please posts it, with a link
// to the profile and what the reporter wrote, in ReportsChannel.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/scherepi/crossroads-backend/auth"
	"github.com/scherepi/crossroads-backend/db"
	"github.com/scherepi/crossroads-backend/respond"
	"github.com/scherepi/crossroads-backend/slack"
)

const (
	profileHTMLMax  = 20000 // bytes
	reportReasonMax = 1000  // characters
)

// setProfileBox is PUT /me/profile-box with {"html": "..."}: the viewer's own
// box. Empty clears it.
func (a *API) setProfileBox(w http.ResponseWriter, r *http.Request) {
	user := auth.User(r.Context())
	var body struct {
		HTML string `json:"html"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.HTML) > profileHTMLMax || !utf8.ValidString(body.HTML) {
		respond.Error(w, http.StatusUnprocessableEntity, "That's too long: the box takes up to 20,000 characters.")
		return
	}
	if strings.TrimSpace(body.HTML) == "" {
		body.HTML = ""
	}
	if err := a.Queries.SetProfileHTML(r.Context(), db.SetProfileHTMLParams{ID: user.ID, ProfileHtml: body.HTML}); err != nil {
		respond.ServerError(w, r, err)
		return
	}
	respond.JSON(w, http.StatusOK, map[string]string{"html": body.HTML})
}

// reportProfile is POST /people/{userID}/report with {"reason": "..."}. A
// second report of the same profile while the first is open changes nothing.
func (a *API) reportProfile(w http.ResponseWriter, r *http.Request) {
	viewer := auth.User(r.Context())
	id, ok := idParam(w, r, "userID")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &body) {
		return
	}
	reason := strings.TrimSpace(body.Reason)
	switch {
	case reason == "":
		respond.Error(w, http.StatusUnprocessableEntity, "Say what's wrong with it.")
		return
	case utf8.RuneCountInString(reason) > reportReasonMax:
		respond.Error(w, http.StatusUnprocessableEntity, "Keep it under 1,000 characters.")
		return
	case id == viewer.ID:
		respond.Error(w, http.StatusUnprocessableEntity, "That's your own profile.")
		return
	}
	person, err := a.Queries.GetUser(r.Context(), id)
	// Only a profile they can see can be reported (profileVisible).
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !profileVisible(viewer, person) {
		respond.Error(w, http.StatusNotFound, "There's nobody here.")
		return
	} else if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	added, err := a.Queries.ReportProfile(r.Context(), db.ReportProfileParams{UserID: id, ReporterID: viewer.ID, Reason: reason})
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	if added > 0 { // not a repeat of one they have open
		go a.postReport(publicName(person.Name, person.NameCustomized), person.ID, viewer, reason)
	}
	respond.JSON(w, http.StatusOK, map[string]bool{"reported": true})
}

// postReport tells the team in ReportsChannel that a profile was reported,
// with a link to it and what the reporter wrote. A failure is only logged:
// the report's in the admin page either way.
func (a *API) postReport(name string, userID int64, reporter *db.User, reason string) {
	if a.Slack == nil || a.ReportsChannel == "" {
		return
	}
	who := slackEscape(publicName(reporter.Name, reporter.NameCustomized))
	if reporter.SlackID != nil {
		who = "<@" + *reporter.SlackID + ">"
	}
	site := strings.TrimSuffix(a.PublicURL, "/")
	quoted := "> " + strings.ReplaceAll(slackEscape(reason), "\n", "\n> ")
	text := fmt.Sprintf(":rotating_light: %s reported <%s/people/%d|%s's profile>:\n%s\n<%s/admin?tab=reports|See reported profiles>",
		who, site, userID, slackEscape(name), quoted, site)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, _, err := a.Slack.Post(ctx, slack.Message{Channel: a.ReportsChannel, Text: text, Username: dmName}); err != nil {
		log.Printf("posting the report of user %d to Slack: %v", userID, err)
	}
}

// corkboardMax bounds a corkboard's layout; each stamp goes on it once.
const corkboardMax = 1000

// pinJSON is where one of someone's stamps sits on the corkboard on their
// profile, x and y 0-1 across and down it. It's tilted however the stamp is.
type pinJSON struct {
	StampID int64   `json:"stamp_id"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
}

// setCorkboard is PUT /me/corkboard with {"pins": [pinJSON]}: where the
// viewer has put stamps from their box on their corkboard, in the order
// they're drawn (last on top). Only their own stamps, each once.
func (a *API) setCorkboard(w http.ResponseWriter, r *http.Request) {
	user := auth.User(r.Context())
	var body struct {
		Pins []pinJSON `json:"pins"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.Pins) > corkboardMax {
		respond.Error(w, http.StatusUnprocessableEntity, "That's more stamps than you have.")
		return
	}
	owned, err := a.Queries.ListSpecialStamps(r.Context(), user.ID)
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	have := map[int64]bool{}
	for _, row := range owned {
		have[row.SpecialStamp.ID] = true
	}
	seen := map[int64]bool{}
	for _, p := range body.Pins {
		switch {
		case !have[p.StampID]:
			respond.Error(w, http.StatusUnprocessableEntity, "You can only pin your own stamps.")
			return
		case seen[p.StampID]:
			respond.Error(w, http.StatusUnprocessableEntity, "Each stamp goes on the board once.")
			return
		case p.X < 0 || p.X > 1 || p.Y < 0 || p.Y > 1:
			respond.Error(w, http.StatusUnprocessableEntity, "That's off the board.")
			return
		}
		seen[p.StampID] = true
	}
	if body.Pins == nil {
		body.Pins = []pinJSON{}
	}
	layout, err := json.Marshal(body.Pins)
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	if err := a.Queries.SetCorkboard(r.Context(), db.SetCorkboardParams{ID: user.ID, Corkboard: layout}); err != nil {
		respond.ServerError(w, r, err)
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"pins": body.Pins})
}

// corkboard is where someone's put stamps on their corkboard, less any that
// have left their box since (stuck on a project, spent, gone).
func corkboard(layout []byte, collection []collectedStampJSON) []pinJSON {
	var pins []pinJSON
	if err := json.Unmarshal(layout, &pins); err != nil {
		return []pinJSON{}
	}
	have := map[int64]bool{}
	for _, s := range collection {
		have[s.ID] = true
	}
	out := []pinJSON{}
	for _, p := range pins {
		if have[p.StampID] {
			out = append(out, p)
		}
	}
	return out
}

type profileReportJSON struct {
	ID           int64     `json:"id"`
	UserID       int64     `json:"user_id"`
	Name         string    `json:"name"` // as profiles show it
	Reason       string    `json:"reason"`
	ReporterName string    `json:"reporter_name"`
	ReportedHTML string    `json:"reported_html"` // the box when it was reported
	CurrentHTML  string    `json:"current_html"`
	CreatedAt    time.Time `json:"created_at"`
}

// adminProfileReports is GET /admin/profile-reports: the open ones, oldest first.
func (a *API) adminProfileReports(w http.ResponseWriter, r *http.Request) {
	rows, err := a.Queries.ListOpenProfileReports(r.Context())
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	out := []profileReportJSON{}
	for _, row := range rows {
		out = append(out, profileReportJSON{ID: row.ID, UserID: row.UserID, Name: publicName(row.Name, row.NameCustomized),
			Reason: row.Reason, ReporterName: row.ReporterName, ReportedHTML: row.ReportedHtml, CurrentHTML: row.CurrentHtml,
			CreatedAt: row.CreatedAt})
	}
	respond.JSON(w, http.StatusOK, out)
}

// adminResolveProfileReports is POST /admin/profile-reports/resolve with
// {"user_id": 3, "clear": true}: resolves every open report of that profile,
// emptying its box if clear.
func (a *API) adminResolveProfileReports(w http.ResponseWriter, r *http.Request) {
	admin := auth.User(r.Context())
	var body struct {
		UserID int64 `json:"user_id"`
		Clear  bool  `json:"clear"`
	}
	if !decode(w, r, &body) {
		return
	}
	ctx := r.Context()
	tx, err := a.Pool.Begin(ctx)
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	defer tx.Rollback(ctx)
	q := a.Queries.WithTx(tx)
	resolved, err := q.ResolveProfileReports(ctx, db.ResolveProfileReportsParams{UserID: body.UserID, ResolvedBy: &admin.ID, Cleared: body.Clear})
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	if body.Clear {
		if err := q.SetProfileHTML(ctx, db.SetProfileHTMLParams{ID: body.UserID}); err != nil {
			respond.ServerError(w, r, err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		respond.ServerError(w, r, err)
		return
	}
	respond.JSON(w, http.StatusOK, map[string]int{"resolved": len(resolved)})
}

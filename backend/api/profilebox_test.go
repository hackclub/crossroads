package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestProfileBox(t *testing.T) {
	e := newEnv(t)
	admin := e.newAdmin(t)
	ada := e.newUser(t, "UADA")
	viewer := e.newUser(t, "UVIEWER")
	other := e.newUser(t, "UOTHER")
	e.goPublic(t, ada)

	box := `<style>p { color: red }</style><p>Hello</p>`
	e.mustCall(t, ada, http.StatusOK, "PUT", "/api/me/profile-box", map[string]string{"html": box}, nil)
	var p struct {
		ProfileHTML string `json:"profile_html"`
	}
	e.mustCall(t, viewer, http.StatusOK, "GET", "/api/people/"+itoa(ada.ID), nil, &p)
	if p.ProfileHTML != box {
		t.Errorf("box %q, want what they wrote", p.ProfileHTML)
	}
	if status := e.call(t, ada, "PUT", "/api/me/profile-box", map[string]string{"html": strings.Repeat("x", 20001)}, nil); status != http.StatusUnprocessableEntity {
		t.Errorf("too long: %d, want 422", status)
	}

	fake := e.withSlack(t)
	e.api.ReportsChannel = "CMAINT"

	// Reports: not your own, not empty, and a second one while it's open is the same report.
	if status := e.call(t, ada, "POST", "/api/people/"+itoa(ada.ID)+"/report", map[string]string{"reason": "hm"}, nil); status != http.StatusUnprocessableEntity {
		t.Errorf("reporting yourself: %d, want 422", status)
	}
	if status := e.call(t, viewer, "POST", "/api/people/"+itoa(ada.ID)+"/report", map[string]string{"reason": "  "}, nil); status != http.StatusUnprocessableEntity {
		t.Errorf("no reason: %d, want 422", status)
	}
	if status := e.call(t, viewer, "GET", "/api/admin/profile-reports", nil, nil); status != http.StatusForbidden {
		t.Errorf("reports for a non-admin: %d, want 403", status)
	}
	e.mustCall(t, viewer, http.StatusOK, "POST", "/api/people/"+itoa(ada.ID)+"/report", map[string]string{"reason": "Rude words"}, nil)
	e.mustCall(t, viewer, http.StatusOK, "POST", "/api/people/"+itoa(ada.ID)+"/report", map[string]string{"reason": "Again"}, nil)
	e.mustCall(t, other, http.StatusOK, "POST", "/api/people/"+itoa(ada.ID)+"/report", map[string]string{"reason": "Mean"}, nil)
	// Tickets, Please posts each new report, not the repeat, with a link to
	// the profile and the note.
	var posts []slackCall
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if posts = fake.called("chat.postMessage"); len(posts) >= 2 {
			break
		}
	}
	time.Sleep(100 * time.Millisecond) // a third (the repeat) would have come by now
	if posts = fake.called("chat.postMessage"); len(posts) != 2 {
		t.Fatalf("%d posts, want one per new report", len(posts))
	}
	texts := ""
	for _, c := range posts {
		texts += c.Body["text"].(string) + "\n"
		if c.Body["channel"] != "CMAINT" || c.Body["username"] != "Tickets, Please" {
			t.Errorf("posted to %v as %v", c.Body["channel"], c.Body["username"])
		}
	}
	for _, want := range []string{"/people/" + itoa(ada.ID) + "|", "> Rude words", "> Mean", "<@UVIEWER>"} {
		if !strings.Contains(texts, want) {
			t.Errorf("posts %q don't have %q", texts, want)
		}
	}

	var reports []struct {
		UserID       int64  `json:"user_id"`
		Reason       string `json:"reason"`
		ReportedHTML string `json:"reported_html"`
	}
	e.mustCall(t, admin, http.StatusOK, "GET", "/api/admin/profile-reports", nil, &reports)
	if len(reports) != 2 || reports[0].Reason != "Rude words" || reports[0].ReportedHTML != box || reports[0].UserID != ada.ID {
		t.Fatalf("open reports %+v", reports)
	}

	var resolved struct {
		Resolved int `json:"resolved"`
	}
	e.mustCall(t, admin, http.StatusOK, "POST", "/api/admin/profile-reports/resolve", map[string]any{"user_id": ada.ID, "clear": true}, &resolved)
	if resolved.Resolved != 2 {
		t.Errorf("resolved %d, want both", resolved.Resolved)
	}
	e.mustCall(t, viewer, http.StatusOK, "GET", "/api/people/"+itoa(ada.ID), nil, &p)
	if p.ProfileHTML != "" {
		t.Errorf("box %q after clearing", p.ProfileHTML)
	}
	e.mustCall(t, admin, http.StatusOK, "GET", "/api/admin/profile-reports", nil, &reports)
	if len(reports) != 0 {
		t.Errorf("still open: %+v", reports)
	}
	// Resolved, they can report it again.
	e.mustCall(t, viewer, http.StatusOK, "POST", "/api/people/"+itoa(ada.ID)+"/report", map[string]string{"reason": "Back again"}, nil)
	e.mustCall(t, admin, http.StatusOK, "GET", "/api/admin/profile-reports", nil, &reports)
	if len(reports) != 1 {
		t.Errorf("after reporting again: %+v", reports)
	}
}

func TestCorkboard(t *testing.T) {
	e := newEnv(t)
	admin := e.newAdmin(t)
	ada := e.newUser(t, "UADA")
	viewer := e.newUser(t, "UVIEWER")
	e.goPublic(t, ada)
	var olive int64
	if err := e.pool.QueryRow(context.Background(), "insert into special_stamp_types (name, description, image_url, rarity, effect) values ('Olive', '', '/x.webp', 'common', 'none') returning id").Scan(&olive); err != nil {
		t.Fatal(err)
	}
	// Two of the same kind: each its own stamp, with its own tilt.
	var stamps []int64
	for range 2 {
		var id int64
		var rotation float64
		if err := e.pool.QueryRow(context.Background(), "insert into special_stamps (user_id, special_stamp_type_id, granted_by) values ($1, $2, $3) returning id, rotation", ada.ID, olive, admin.ID).Scan(&id, &rotation); err != nil {
			t.Fatal(err)
		}
		if rotation < -15 || rotation > 15 {
			t.Errorf("made with a tilt of %v, want -15 to 15", rotation)
		}
		stamps = append(stamps, id)
	}

	var p struct {
		Collection []struct {
			ID int64 `json:"id"`
		} `json:"collection"`
		Corkboard []struct {
			StampID int64   `json:"stamp_id"`
			X       float64 `json:"x"`
		} `json:"corkboard"`
	}
	e.mustCall(t, viewer, http.StatusOK, "GET", "/api/people/"+itoa(ada.ID), nil, &p)
	if len(p.Collection) != 2 {
		t.Errorf("collection %+v, want both stamps", p.Collection)
	}

	pin := func(id int64, x float64) map[string]any { return map[string]any{"stamp_id": id, "x": x, "y": 0.5} }
	for name, pins := range map[string][]any{
		"not hers":      {pin(stamps[1]+1000, 0.5)},
		"twice":         {pin(stamps[0], 0.2), pin(stamps[0], 0.4)},
		"off the board": {pin(stamps[0], 1.5)},
	} {
		if status := e.call(t, ada, "PUT", "/api/me/corkboard", map[string]any{"pins": pins}, nil); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, want 422", name, status)
		}
	}
	e.mustCall(t, ada, http.StatusOK, "PUT", "/api/me/corkboard", map[string]any{"pins": []any{pin(stamps[1], 0.3), pin(stamps[0], 0.7)}}, nil)
	e.mustCall(t, viewer, http.StatusOK, "GET", "/api/people/"+itoa(ada.ID), nil, &p)
	if len(p.Corkboard) != 2 || p.Corkboard[0].StampID != stamps[1] || p.Corkboard[1].X != 0.7 {
		t.Errorf("corkboard %+v", p.Corkboard)
	}
	// One stuck on a project leaves her box, and the board.
	project := e.createProject(t, ada, map[string]any{"name": "one"})
	if _, err := e.pool.Exec(context.Background(), "update special_stamps set project_id = $2, pos_x = 0.5, pos_y = 0.5, placed_at = now() where id = $1", stamps[1], project.ID); err != nil {
		t.Fatal(err)
	}
	e.mustCall(t, viewer, http.StatusOK, "GET", "/api/people/"+itoa(ada.ID), nil, &p)
	if len(p.Collection) != 1 || len(p.Corkboard) != 1 || p.Corkboard[0].StampID != stamps[0] {
		t.Errorf("after sticking one on a project: collection %+v, corkboard %+v", p.Collection, p.Corkboard)
	}
}

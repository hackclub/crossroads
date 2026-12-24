package api_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/scherepi/crossroads-backend/api"
	"github.com/scherepi/crossroads-backend/db"
)

func TestFrostEmbers(t *testing.T) {
	e := newEnv(t)
	now := time.Now()
	// Two grants, each 10 hours' worth of ice: 100 embers.
	e.api.Frost = api.FrostGoal{Starts: now.Add(-time.Hour), Ends: now.Add(24 * time.Hour), StepSeconds: 10 * 3600, Steps: 2}
	ada := e.newUser(t, "U1")
	bo := e.newUser(t, "U2")
	reviewer := e.newReviewer(t)
	ctx := context.Background()
	ship := func(owner int64, status string, seconds int, at time.Time) {
		t.Helper()
		var project int64
		if err := e.pool.QueryRow(ctx, "insert into projects (user_id, name) values ($1, 'p') returning id", owner).Scan(&project); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, `insert into submissions (project_id, hackatime_projects, status, hackatime_seconds, new_seconds, submitted_at,
			reviewer_id, reviewed_at, feedback)
			values ($1, '{}', $2::submission_status, $3::integer, $3::integer, $4,
			case when $2::text <> 'pending' then $5::bigint end,
			case when $2::text <> 'pending' then now() end,
			case when $2::text = 'rejected' then 'no' end)`,
			project, status, seconds, at, reviewer.ID); err != nil {
			t.Fatal(err)
		}
	}
	ship(ada.ID, "pending", 7*3600, now.Add(-30*time.Minute))  // 70 embers
	ship(ada.ID, "rejected", 5*3600, now.Add(-20*time.Minute)) // rejected: none
	ship(ada.ID, "pending", 9*3600, now.Add(-2*time.Hour))     // before the frost: none
	ship(bo.ID, "pending", 20*3600, now.Add(-10*time.Minute))  // 200 embers

	type grant struct {
		ID          string  `json:"id"`
		Ice         int64   `json:"ice"`
		Melted      int64   `json:"melted"`
		ThawedBy    *string `json:"thawed_by"`
		ThawedByYou bool    `json:"thawed_by_you"`
	}
	type frost struct {
		Grants []grant `json:"grants"`
		Embers struct {
			Earned int64 `json:"earned"`
			Laid   int64 `json:"laid"`
		} `json:"embers"`
	}
	lay := func(who any, grantID string, embers int64, want int) (got frost) {
		t.Helper()
		u := ada
		if who == "bo" {
			u = bo
		}
		e.mustCall(t, u, want, "POST", "/api/frost/embers", map[string]any{"grant": grantID, "embers": embers}, &got)
		return got
	}

	// An item locked behind the mouse grant: not in the shop until it thaws.
	var mouseItem int64
	if err := e.pool.QueryRow(ctx, `insert into shop_items (kind, name, price, frost_grant) values ('physical', 'Mouse grant', 5, 'mouse') returning id`).Scan(&mouseItem); err != nil {
		t.Fatal(err)
	}
	inShop := func() bool {
		t.Helper()
		var items []struct {
			ID int64 `json:"id"`
		}
		e.mustCall(t, ada, http.StatusOK, "GET", "/api/shop/items", nil, &items)
		for _, i := range items {
			if i.ID == mouseItem {
				return true
			}
		}
		return false
	}
	if inShop() {
		t.Error("the mouse grant's item is in the shop before it thawed")
	}
	// Verified, so it's the frost that turns the order away, not that.
	e.verification.set(ada, "verified_eligible")
	e.mustCall(t, ada, http.StatusNotFound, "POST", fmt.Sprintf("/api/shop/items/%d/orders", mouseItem), map[string]any{}, nil)

	var got frost
	e.mustCall(t, ada, http.StatusOK, "GET", "/api/frost", nil, &got)
	if got.Embers.Earned != 70 || got.Embers.Laid != 0 || len(got.Grants) != 2 || got.Grants[0].ID != "mouse" || got.Grants[0].Ice != 100 {
		t.Fatalf("at the start, got %+v", got)
	}

	got = lay("ada", "mouse", 50, http.StatusOK)
	if got.Embers.Laid != 50 || got.Grants[0].Melted != 50 {
		t.Errorf("after laying 50, got %+v", got)
	}
	// Only 20 left to lay: that's all that goes on.
	got = lay("ada", "mouse", 50, http.StatusOK)
	if got.Embers.Laid != 70 || got.Grants[0].Melted != 70 {
		t.Errorf("after laying the last 20, got %+v", got)
	}
	lay("ada", "keyboard", 10, http.StatusConflict) // none left

	// The mouse grant only needs 30 more: Bo's other 170 stay theirs.
	got = lay("bo", "mouse", 200, http.StatusOK)
	if got.Embers.Laid != 30 || got.Grants[0].Melted != 100 || got.Grants[0].ThawedBy == nil || *got.Grants[0].ThawedBy != "Someone" || !got.Grants[0].ThawedByYou {
		t.Errorf("after Bo thawed it, got %+v", got)
	}
	e.mustCall(t, ada, http.StatusOK, "GET", "/api/frost", nil, &got)
	if got.Grants[0].ThawedByYou {
		t.Errorf("Ada didn't thaw it, got %+v", got.Grants[0])
	}
	if !inShop() {
		t.Error("the mouse grant's item isn't in the shop now it's thawed")
	}
	lay("bo", "mouse", 10, http.StatusConflict)            // already thawed
	lay("bo", "audio", 10, http.StatusUnprocessableEntity) // not one of the two in play
	lay("bo", "keyboard", 0, http.StatusUnprocessableEntity)

	// Once Bo's profile is public, it names them.
	if _, err := e.pool.Exec(ctx, "update users set profile_public_at = now() where id = $1", bo.ID); err != nil {
		t.Fatal(err)
	}
	e.mustCall(t, ada, http.StatusOK, "GET", "/api/frost", nil, &got)
	if got.Grants[0].ThawedBy == nil || *got.Grants[0].ThawedBy == "Someone" {
		t.Errorf("a public profile should be named, got %+v", got.Grants[0])
	}

	// The leaderboard: Ada laid 70, Bo 30, and Bo is named now.
	var board struct {
		Leaders []struct {
			Name     string `json:"name"`
			Laid     int64  `json:"laid"`
			You      bool   `json:"you"`
			Favorite string `json:"favorite"`
		} `json:"leaders"`
	}
	e.mustCall(t, ada, http.StatusOK, "GET", "/api/frost", nil, &board)
	if len(board.Leaders) != 2 || board.Leaders[0].Laid != 70 || !board.Leaders[0].You || board.Leaders[0].Name != "Someone" ||
		board.Leaders[1].Laid != 30 || board.Leaders[1].You || board.Leaders[1].Name == "Someone" || board.Leaders[0].Favorite != "mouse" {
		t.Errorf("leaderboard: got %+v", board.Leaders)
	}

	// After the deadline nothing more goes on, and what thawed stays in the shop.
	e.api.Frost.Ends = now.Add(-time.Minute)
	lay("bo", "keyboard", 10, http.StatusConflict)
	if !inShop() {
		t.Error("the mouse grant's item left the shop when the frost ended")
	}
}

// TestFrostTakenBack: embers from a ship that's rejected or deflated stop
// counting, and the ice they melted comes back, except on a grant that has
// thawed (it goes on the frozen grants instead) and after the frost ends.
func TestFrostTakenBack(t *testing.T) {
	e := newEnv(t)
	now := time.Now()
	// Three grants of 100 embers each.
	e.api.Frost = api.FrostGoal{Starts: now.Add(-time.Hour), Ends: now.Add(24 * time.Hour), StepSeconds: 10 * 3600, Steps: 3}
	ada := e.newUser(t, "U1")
	bo := e.newUser(t, "U2")
	cy := e.newUser(t, "U3")
	reviewer := e.newReviewer(t)
	ctx := context.Background()
	// Ada isn't a participant: everyone earns embers.
	if _, err := e.pool.Exec(ctx, "update users set role = 'admin' where id = $1", ada.ID); err != nil {
		t.Fatal(err)
	}
	ship := func(owner int64, hours int) (id int64) {
		t.Helper()
		var project int64
		if err := e.pool.QueryRow(ctx, "insert into projects (user_id, name) values ($1, 'p') returning id", owner).Scan(&project); err != nil {
			t.Fatal(err)
		}
		if err := e.pool.QueryRow(ctx, `insert into submissions (project_id, hackatime_projects, status, hackatime_seconds, new_seconds, submitted_at)
			values ($1, '{}', 'pending', $2::integer, $2::integer, now() - interval '1 minute') returning id`, project, hours*3600).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	review := func(ship int64, status string, approvedHours *int) {
		t.Helper()
		var approved *int
		if approvedHours != nil {
			s := *approvedHours * 3600
			approved = &s
		}
		if _, err := e.pool.Exec(ctx, `update submissions set status = $2::submission_status, approved_seconds = $3, reviewer_id = $4, reviewed_at = now(),
			feedback = case when $2::text = 'rejected' then 'no' end where id = $1`, ship, status, approved, reviewer.ID); err != nil {
			t.Fatal(err)
		}
	}
	type frost struct {
		Grants []struct {
			ID       string  `json:"id"`
			Melted   int64   `json:"melted"`
			ThawedBy *string `json:"thawed_by"`
		} `json:"grants"`
		Embers struct {
			Earned int64 `json:"earned"`
			Laid   int64 `json:"laid"`
		} `json:"embers"`
		Leaders []struct {
			Laid int64 `json:"laid"`
		} `json:"leaders"`
	}
	look := func(who *db.User) (got frost) {
		t.Helper()
		e.mustCall(t, who, http.StatusOK, "GET", "/api/frost", nil, &got)
		return got
	}
	melted := func(f frost) (m [3]int64) {
		for i, g := range f.Grants {
			m[i] = g.Melted
		}
		return m
	}
	var mouseItem int64
	if err := e.pool.QueryRow(ctx, `insert into shop_items (kind, name, price, frost_grant) values ('physical', 'Mouse grant', 5, 'mouse') returning id`).Scan(&mouseItem); err != nil {
		t.Fatal(err)
	}
	inShop := func() bool {
		t.Helper()
		var items []struct {
			ID int64 `json:"id"`
		}
		e.mustCall(t, bo, http.StatusOK, "GET", "/api/shop/items", nil, &items)
		return slices.ContainsFunc(items, func(i struct {
			ID int64 `json:"id"`
		}) bool {
			return i.ID == mouseItem
		})
	}

	adaShip := ship(ada.ID, 10)
	boShip := ship(bo.ID, 6)
	if got := look(ada); got.Embers.Earned != 100 {
		t.Fatalf("an admin's ship should earn embers too, got %+v", got.Embers)
	}
	e.mustCall(t, ada, http.StatusOK, "POST", "/api/frost/embers", map[string]any{"grant": "mouse", "embers": 100}, nil)
	e.mustCall(t, bo, http.StatusOK, "POST", "/api/frost/embers", map[string]any{"grant": "keyboard", "embers": 60}, nil)
	if got := look(bo); melted(got) != [3]int64{100, 60, 0} || got.Grants[0].ThawedBy == nil || !inShop() {
		t.Fatalf("after laying, got %+v", got)
	}

	// Bo's ship is deflated to 3 hours: 30 of their 60 come off the keyboard.
	three := 3
	review(boShip, "awaiting_hq", &three)
	if got := look(bo); got.Embers.Earned != 30 || got.Embers.Laid != 30 || melted(got) != [3]int64{100, 30, 0} {
		t.Fatalf("after the deflation, got %+v", got)
	}

	// Ada's ship is rejected. The mouse grant stays thawed, and its 100 come
	// off the frozen grants instead: all the keyboard has.
	review(adaShip, "rejected", nil)
	got := look(ada)
	if got.Embers.Earned != 0 || got.Embers.Laid != 0 || melted(got) != [3]int64{100, 0, 0} || got.Grants[0].ThawedBy == nil || !inShop() {
		t.Fatalf("after the rejection, got %+v", got)
	}
	if len(got.Leaders) != 1 || got.Leaders[0].Laid != 30 {
		t.Errorf("only Bo's 30 still count on the leaderboard, got %+v", got.Leaders)
	}
	// Nothing to lay: what Ada ships next first pays back what they laid.
	ship(ada.ID, 4)
	if got := look(ada); got.Embers.Earned != 40 || got.Embers.Laid != 40 {
		t.Fatalf("after shipping again, got %+v", got.Embers)
	}
	e.mustCall(t, ada, http.StatusConflict, "POST", "/api/frost/embers", map[string]any{"grant": "keyboard", "embers": 10}, nil)

	// Cy lays 80: 60 of the mouse's ice is still owed, so 20 more show.
	cyShip := ship(cy.ID, 8)
	e.mustCall(t, cy, http.StatusOK, "POST", "/api/frost/embers", map[string]any{"grant": "keyboard", "embers": 80}, nil)
	if got := look(cy); melted(got) != [3]int64{100, 50, 0} {
		t.Fatalf("after Cy laid, got %+v", got)
	}

	// Once the frost is over the ice stays: rejecting Cy now takes Cy's
	// embers, but not the keyboard's melt.
	e.api.Frost.Ends = time.Now()
	look(cy) // the first look after the end settles it
	review(cyShip, "rejected", nil)
	if got := look(cy); got.Embers.Laid != 0 || melted(got) != [3]int64{100, 50, 0} || !inShop() {
		t.Fatalf("after the end, got %+v", got)
	}
}

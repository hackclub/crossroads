package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

type featuredProject struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	ApprovedSeconds int    `json:"approved_seconds"`
	Excellent       bool   `json:"excellent"`
	Owner           struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"owner"`
	Stamps []struct {
		ID    int64   `json:"id"`
		X     float64 `json:"x"`
		Award bool    `json:"award"`
	} `json:"stamps"`
}

// projectOfShip is the project a ship belongs to.
func (e *env) projectOfShip(t *testing.T, submissionID int64) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), "select project_id from submissions where id = $1", submissionID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestStampOfExcellence(t *testing.T) {
	e := newEnv(t)
	reviewer := e.newReviewer(t)
	ada, ship := e.shipFor(t, "UADA", 3)
	adaProject := e.projectOfShip(t, ship)
	other := e.createProject(t, ada, projectNamed("other-one", "ht-other"))
	award := "/api/review/projects/" + itoa(adaProject) + "/excellence"

	// Participants can't award it, and nobody can award their own project.
	if status := e.call(t, e.newUser(t, "UNOBODY"), "POST", award, nil, nil); status != http.StatusForbidden {
		t.Errorf("a participant awarding: %d, want 403", status)
	}
	var given struct {
		StampID   int64   `json:"stamp_id"`
		AwardedBy *string `json:"awarded_by"`
	}
	e.mustCall(t, reviewer, http.StatusCreated, "POST", award, nil, &given)
	if status := e.call(t, reviewer, "POST", award, nil, nil); status != http.StatusConflict {
		t.Errorf("awarding twice: %d, want 409", status)
	}

	// It's on the project already, and the review page says so.
	var detail struct {
		Excellence *struct {
			StampID int64 `json:"stamp_id"`
		} `json:"excellence"`
	}
	e.mustCall(t, reviewer, http.StatusOK, "GET", "/api/review/submissions/"+itoa(ship), nil, &detail)
	if detail.Excellence == nil || detail.Excellence.StampID != given.StampID {
		t.Errorf("review page's excellence: %+v, want stamp %d", detail.Excellence, given.StampID)
	}
	var p profile
	e.mustCall(t, ada, http.StatusOK, "GET", "/api/people/"+itoa(ada.ID), nil, &p)
	stuck := false
	for _, pr := range p.Projects {
		if pr.ID == adaProject && len(pr.Stamps) == 1 {
			stuck = true
		}
	}
	if !stuck {
		t.Errorf("the award isn't on the project: %+v", p.Projects)
	}

	// Its owner moves it, takes it off, and can't put it on another project.
	placement := "/api/special-stamps/" + itoa(given.StampID) + "/placement"
	e.mustCall(t, ada, http.StatusOK, "POST", placement, map[string]any{"project_id": adaProject, "x": 0.2, "y": 0.3}, nil)
	var off struct {
		ProjectID        *int64 `json:"project_id"`
		AwardedProjectID *int64 `json:"awarded_project_id"`
	}
	e.mustCall(t, ada, http.StatusOK, "DELETE", placement, nil, &off)
	if off.ProjectID != nil || off.AwardedProjectID == nil || *off.AwardedProjectID != adaProject {
		t.Errorf("taken off: %+v", off)
	}
	if status := e.call(t, ada, "POST", placement, map[string]any{"project_id": other.ID, "x": 0.5, "y": 0.5}, nil); status != http.StatusConflict {
		t.Errorf("sticking it on another project: %d, want 409", status)
	}
	e.mustCall(t, ada, http.StatusOK, "POST", placement, map[string]any{"project_id": adaProject, "x": 0.5, "y": 0.5}, nil)
	// Someone else's stamp is someone else's.
	if status := e.call(t, reviewer, "DELETE", placement, nil, nil); status != http.StatusNotFound {
		t.Errorf("someone else taking it off: %d, want 404", status)
	}

	// Other stamps still stay where they're stuck.
	admin := e.newAdmin(t)
	var collectible stampType
	e.mustCall(t, admin, http.StatusCreated, "POST", "/api/admin/special-stamp-types",
		map[string]any{"name": "Lotus", "rarity": "common", "effect": "none"}, &collectible)
	var plain struct {
		ID int64 `json:"id"`
	}
	e.mustCall(t, admin, http.StatusCreated, "POST", "/api/admin/users/"+itoa(ada.ID)+"/special-stamps",
		map[string]any{"special_stamp_type_id": collectible.ID}, &plain)
	plainPlacement := "/api/special-stamps/" + itoa(plain.ID) + "/placement"
	e.mustCall(t, ada, http.StatusOK, "POST", plainPlacement, map[string]any{"project_id": other.ID, "x": 0.5, "y": 0.5}, nil)
	if status := e.call(t, ada, "DELETE", plainPlacement, nil, nil); status != http.StatusConflict {
		t.Errorf("taking off an ordinary stamp: %d, want 409", status)
	}

	// Taken back by the reviewer who gave it; anyone else can't.
	if status := e.call(t, e.newStageReviewer(t, "UOTHERREVIEWER", true, false, false), "DELETE", award, nil, nil); status != http.StatusForbidden {
		t.Errorf("another reviewer taking it back: %d, want 403", status)
	}
	e.mustCall(t, reviewer, http.StatusNoContent, "DELETE", award, nil, nil)
	e.mustCall(t, reviewer, http.StatusOK, "GET", "/api/review/submissions/"+itoa(ship), nil, &detail)
	if detail.Excellence != nil {
		t.Errorf("still awarded after taking it back: %+v", detail.Excellence)
	}
}

func TestFeaturedTrain(t *testing.T) {
	e := newEnv(t)
	reviewer := e.newReviewer(t)
	viewer := e.newUser(t, "UVIEWER")

	featured := func() []featuredProject {
		t.Helper()
		var out []featuredProject
		e.mustCall(t, viewer, http.StatusOK, "GET", "/api/featured-projects", nil, &out)
		return out
	}
	if got := featured(); len(got) != 0 {
		t.Fatalf("nothing approved yet, but the train has %+v", got)
	}

	// Seven people, each with an approved project, approved in this order.
	projects := []int64{}
	for i := range 7 {
		slack := fmt.Sprintf("UMAKER%d", i)
		maker, ship := e.shipFor(t, slack, i+1)
		e.goPublic(t, maker)
		e.approveAllTheWay(t, reviewer, ship)
		projects = append(projects, e.projectOfShip(t, ship))
	}
	// One more, shipped and never reviewed: not featured.
	waiting, _ := e.shipFor(t, "UWAITING", 2)
	e.goPublic(t, waiting)

	// No awards: the five most recently approved fill it, newest first.
	got := featured()
	if len(got) != 5 {
		t.Fatalf("train %+v, want 5 projects", got)
	}
	for i, p := range got {
		if p.ID != projects[6-i] || p.Excellent {
			t.Errorf("car %d: %+v, want project %d, not awarded", i, p, projects[6-i])
		}
	}
	if got[0].ApprovedSeconds != 7*3600 || got[0].Owner.Name != "Test" {
		t.Errorf("first car %+v", got[0])
	}

	// Two awards go first, the latest first, with their stamps; three of the
	// rest fill it up to five.
	for _, i := range []int{1, 3} {
		e.mustCall(t, reviewer, http.StatusCreated, "POST", "/api/review/projects/"+itoa(projects[i])+"/excellence", nil, nil)
	}
	got = featured()
	if len(got) != 5 || got[0].ID != projects[3] || got[1].ID != projects[1] || !got[0].Excellent || !got[1].Excellent {
		t.Fatalf("train %+v, want projects %d and %d first", got, projects[3], projects[1])
	}
	if len(got[0].Stamps) != 1 || !got[0].Stamps[0].Award {
		t.Errorf("awarded car's stamps: %+v", got[0].Stamps)
	}
	seen := map[int64]bool{}
	for _, p := range got {
		if seen[p.ID] {
			t.Errorf("project %d is on the train twice", p.ID)
		}
		seen[p.ID] = true
	}

	// Every one awarded: all seven ride, and no more than ten ever do.
	for _, i := range []int{0, 2, 4, 5, 6} {
		e.mustCall(t, reviewer, http.StatusCreated, "POST", "/api/review/projects/"+itoa(projects[i])+"/excellence", nil, nil)
	}
	if got = featured(); len(got) != 7 {
		t.Errorf("seven awarded, train has %d", len(got))
	}

	// A hard-rejected project leaves the train.
	if _, err := e.pool.Exec(context.Background(), "update projects set resubmit_blocked_at = now() where id = $1", projects[6]); err != nil {
		t.Fatal(err)
	}
	for _, p := range featured() {
		if p.ID == projects[6] {
			t.Error("a hard-rejected project is still featured")
		}
	}

	if status := e.call(t, nil, "GET", "/api/featured-projects", nil, nil); status != http.StatusUnauthorized {
		t.Errorf("signed out: %d, want 401", status)
	}
}

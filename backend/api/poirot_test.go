package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/scherepi/crossroads-backend/devlapse"
	"github.com/scherepi/crossroads-backend/lapse"
)

func TestAdminSendsAllLapsesToPoirot(t *testing.T) {
	e := newEnv(t)
	e.withOutsideChecks(t)
	lapseServer := httptest.NewServer(devlapse.New().Routes())
	t.Cleanup(lapseServer.Close)

	type payload struct {
		Timelapses []string `json:"timelapses"`
	}
	got := make(chan payload, 1)
	poirot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/processLapses" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("poirot got %s %s with Content-Type %q", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
		}
		var p payload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Errorf("poirot body: %v", err)
		}
		got <- p
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(poirot.Close)
	e.api.Lapse = lapse.New(lapse.Config{BaseURL: lapseServer.URL, PoirotURL: poirot.URL, PoirotSecret: ""})

	admin := e.newAdmin(t)
	user := e.newUser(t, "UALL")
	e.hackatime.set("UALL", "ht-one", 3600)
	// Two public timelapses per Hackatime project, plus linked ones: one on a
	// project with Hackatime links and one on a project without any.
	p := e.createProject(t, user, projectNamed("everything", "ht-one", "ht-two"))
	e.mustCall(t, user, http.StatusOK, "POST", "/api/projects/"+itoa(p.ID)+"/timelapses",
		map[string]any{"link": "UALL_desk1"}, nil)
	onlyLinked := e.createProject(t, user, projectNamed("only-linked"))
	e.mustCall(t, user, http.StatusOK, "POST", "/api/projects/"+itoa(onlyLinked.ID)+"/timelapses",
		map[string]any{"link": "UALL_desk2"}, nil)

	e.mustCall(t, user, http.StatusForbidden, "POST", "/api/admin/poirot/lapses", nil, nil)

	var res struct {
		Lapses int `json:"lapses"`
		Failed int `json:"failed"`
	}
	e.mustCall(t, admin, http.StatusOK, "POST", "/api/admin/poirot/lapses", nil, &res)
	if res.Lapses != 6 || res.Failed != 0 {
		t.Errorf("sent %d lapses with %d failures, want 6 and 0", res.Lapses, res.Failed)
	}
	select {
	case p := <-got:
		if len(p.Timelapses) != 6 {
			t.Errorf("poirot got %d timelapses, want 6: %v", len(p.Timelapses), p.Timelapses)
		}
		for _, u := range p.Timelapses {
			if u == "" {
				t.Error("poirot got an empty playback URL")
			}
		}
	case <-time.After(3 * time.Second):
		t.Fatal("poirot wasn't sent the lapses")
	}

	e.api.Lapse = nil
	e.mustCall(t, admin, http.StatusServiceUnavailable, "POST", "/api/admin/poirot/lapses", nil, nil)
}

func TestReviewPoirotData(t *testing.T) {
	e := newEnv(t)
	const id = "0a570ffa-7f8a-4241-9086-414320cd891a"
	poirot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer review-secret" {
			t.Errorf("poirot got %s with Authorization %q", r.Method, r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/processLapses":
			if got := r.URL.Query()["video_url"]; len(got) > 0 {
				want := []string{"https://example.com/a.mp4", "https://example.com/missing.mp4"}
				if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
					t.Errorf("video_url = %v, want %v", got, want)
				}
				// Include an unrelated analysis too: the API filters it out.
				io.WriteString(w, `{"items":[{"id":"`+id+`","status":"done","video_url":"https://example.com/a.mp4","link":"https://example.com/a.mp4"},{"id":"11111111-1111-1111-1111-111111111111","status":"done","video_url":"https://example.com/other.mp4","link":"https://example.com/other.mp4"}]}`)
				return
			}
			if got := r.URL.Query().Get("limit"); got != "5" {
				t.Errorf("limit = %q, want 5", got)
			}
			io.WriteString(w, `{"items":[{"id":"`+id+`","status":"done","link":"https://example.com/a.mp4"}]}`)
		case "/processLapses/" + id:
			io.WriteString(w, `{"id":"`+id+`","status":"done","timeline":{"cuts":[]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"error":"Lapse analysis not found"}`)
		}
	}))
	t.Cleanup(poirot.Close)
	e.api.Lapse = lapse.New(lapse.Config{PoirotURL: poirot.URL, PoirotSecret: "review-secret"})

	participant := e.newUser(t, "UPART")
	reviewer := e.newReviewer(t)
	e.mustCall(t, participant, http.StatusForbidden, "GET", "/api/review/poirot", nil, nil)
	if status := e.call(t, nil, "GET", "/api/review/poirot", nil, nil); status != http.StatusUnauthorized {
		t.Errorf("signed-out GET /review/poirot: got %d, want 401", status)
	}

	var list struct {
		Items []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Link   string `json:"link"`
		} `json:"items"`
	}
	e.mustCall(t, reviewer, http.StatusOK, "GET", "/api/review/poirot?limit=5", nil, &list)
	if len(list.Items) != 1 || list.Items[0].ID != id || list.Items[0].Status != "done" || list.Items[0].Link != "https://example.com/a.mp4" {
		t.Errorf("list: %+v", list)
	}

	var one struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	e.mustCall(t, reviewer, http.StatusOK, "GET", "/api/review/poirot/"+id, nil, &one)
	if one.ID != id || one.Status != "done" {
		t.Errorf("one: %+v", one)
	}

	lookupPath := "/api/review/poirot/lookup?url=https%3A%2F%2Fexample.com%2Fa.mp4&url=https%3A%2F%2Fexample.com%2Fmissing.mp4"
	e.mustCall(t, participant, http.StatusForbidden, "GET", lookupPath, nil, nil)
	if status := e.call(t, nil, "GET", lookupPath, nil, nil); status != http.StatusUnauthorized {
		t.Errorf("signed-out GET /review/poirot/lookup: got %d, want 401", status)
	}
	e.mustCall(t, reviewer, http.StatusOK, "GET", lookupPath, nil, &list)
	if len(list.Items) != 1 || list.Items[0].ID != id || list.Items[0].Link != "https://example.com/a.mp4" {
		t.Errorf("lookup: %+v", list)
	}
	e.mustCall(t, reviewer, http.StatusUnprocessableEntity, "GET", "/api/review/poirot/lookup", nil, nil)
	e.mustCall(t, reviewer, http.StatusUnprocessableEntity, "GET", "/api/review/poirot/lookup?url=not-a-url", nil, nil)

	e.mustCall(t, reviewer, http.StatusNotFound, "GET", "/api/review/poirot/00000000-0000-0000-0000-000000000000", nil, nil)
	e.mustCall(t, reviewer, http.StatusNotFound, "GET", "/api/review/poirot/not-a-uuid", nil, nil)

	// Admins can turn Poirot off for review globally.
	admin := e.newAdmin(t)
	var settings struct {
		PoirotEnabled bool `json:"poirot_enabled"`
	}
	e.mustCall(t, admin, http.StatusOK, "PATCH", "/api/admin/review-settings", map[string]any{"poirot_enabled": false}, &settings)
	if settings.PoirotEnabled {
		t.Error("poirot_enabled didn't turn off")
	}
	var disabled struct {
		Items    []json.RawMessage `json:"items"`
		Disabled bool              `json:"disabled"`
	}
	e.mustCall(t, reviewer, http.StatusOK, "GET", lookupPath, nil, &disabled)
	if !disabled.Disabled || len(disabled.Items) != 0 {
		t.Errorf("disabled lookup: %+v", disabled)
	}
	e.mustCall(t, reviewer, http.StatusOK, "GET", "/api/review/poirot?limit=5", nil, &disabled)
	if !disabled.Disabled || len(disabled.Items) != 0 {
		t.Errorf("disabled list: %+v", disabled)
	}
	e.mustCall(t, reviewer, http.StatusServiceUnavailable, "GET", "/api/review/poirot/"+id, nil, nil)
	e.mustCall(t, admin, http.StatusOK, "PATCH", "/api/admin/review-settings", map[string]any{"poirot_enabled": true}, &settings)
	if !settings.PoirotEnabled {
		t.Error("poirot_enabled didn't turn back on")
	}

	e.api.Lapse = nil
	e.mustCall(t, reviewer, http.StatusServiceUnavailable, "GET", "/api/review/poirot", nil, nil)
}

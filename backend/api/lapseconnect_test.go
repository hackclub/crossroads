package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/scherepi/crossroads-backend/api"
	"github.com/scherepi/crossroads-backend/auth"
	"github.com/scherepi/crossroads-backend/db"
	"github.com/scherepi/crossroads-backend/devlapse"
	"github.com/scherepi/crossroads-backend/lapse"
)

// withLapseConnect gives the API dev mode's fake Lapse with connecting on,
// as main.go does in dev mode.
func (e *env) withLapseConnect(t *testing.T) *devlapse.Fake {
	t.Helper()
	fake := devlapse.New()
	server := httptest.NewServer(fake.Routes())
	t.Cleanup(server.Close)
	e.api.Lapse = lapse.New(lapse.Config{
		BaseURL: server.URL, ClientID: "dev", ClientSecret: "dev", RedirectURL: "https://crossroads.test/api/lapse/callback",
	})
	e.api.LapseTokenKey = api.LapseTokenKey("test")
	e.api.LapseDevHints = true
	return fake
}

// browse makes a request as user with cookies, and returns the response.
func (e *env) browse(t *testing.T, user *db.User, method, target string, cookies []*http.Cookie) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	req = req.WithContext(auth.WithUser(req.Context(), user))
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec.Result()
}

type lapseStatus struct {
	Available    bool   `json:"available"`
	Connected    bool   `json:"connected"`
	Expired      bool   `json:"expired"`
	Handle       string `json:"handle"`
	ShipInReview bool   `json:"ship_in_review"`
}

// connectLapse goes through connecting as user, the way a browser does, and
// returns where it ended up.
func (e *env) connectLapse(t *testing.T, user *db.User, returnTo string, tamper func(url.Values)) *url.URL {
	t.Helper()
	start := e.browse(t, user, "GET", "/api/lapse/connect?return="+url.QueryEscape(returnTo), nil)
	if start.StatusCode != http.StatusFound {
		t.Fatalf("connect: got %d", start.StatusCode)
	}
	// Lapse approves, and sends them back to the callback.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	approved, err := client.Get(start.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	approved.Body.Close()
	callback, err := url.Parse(approved.Header.Get("Location"))
	if err != nil || callback.Path != "/api/lapse/callback" {
		t.Fatalf("Lapse sent them to %q", approved.Header.Get("Location"))
	}
	q := callback.Query()
	if tamper != nil {
		tamper(q)
	}
	done := e.browse(t, user, "GET", callback.Path+"?"+q.Encode(), start.Cookies())
	if done.StatusCode != http.StatusFound {
		t.Fatalf("callback: got %d", done.StatusCode)
	}
	where, _ := url.Parse(done.Header.Get("Location"))
	return where
}

func TestConnectLapseLinksUnlistedTimelapses(t *testing.T) {
	e := newEnv(t)
	e.withOutsideChecks(t)
	fake := e.withLapseConnect(t)
	reviewer := e.newReviewer(t)
	user := e.newUser(t, "UCON")
	p := e.createProject(t, user, hardwareNamed("clock", "ht-clock"))

	var status lapseStatus
	e.mustCall(t, user, http.StatusOK, "GET", "/api/lapse", nil, &status)
	if !status.Available || status.Connected || status.ShipInReview {
		t.Errorf("before: %+v", status)
	}
	ship := e.submitHours(t, user, "UCON", p, "ht-clock", 3*3600)
	e.mustCall(t, user, http.StatusOK, "GET", "/api/lapse", nil, &status)
	if !status.ShipInReview {
		t.Error("a ship waiting for review isn't ship_in_review")
	}

	// A state that isn't theirs is refused.
	where := e.connectLapse(t, user, "/projects/"+itoa(p.ID), func(q url.Values) { q.Set("state", "forged.state") })
	if where.Query().Get("lapse") != "expired" {
		t.Errorf("forged state ended at %s", where)
	}

	// Connecting links the unlisted one on ht-clock, not the one on no project.
	where = e.connectLapse(t, user, "/projects/"+itoa(p.ID), nil)
	if where.Path != "/projects/"+itoa(p.ID) || where.Query().Get("lapse") != "connected" || where.Query().Get("linked") != "1" {
		t.Errorf("connecting ended at %s", where)
	}
	var source string
	if err := e.pool.QueryRow(context.Background(), "select source from project_timelapses where project_id = $1", p.ID).Scan(&source); err != nil || source != "lapse_sync" {
		t.Errorf("linked: %q %v", source, err)
	}
	e.mustCall(t, user, http.StatusOK, "GET", "/api/lapse", nil, &status)
	if !status.Connected || status.Handle != "ucon" {
		t.Errorf("after: %+v", status)
	}

	// The reviewer sees it, unlisted.
	var d struct {
		Lapse lapseReport `json:"lapse"`
	}
	e.mustCall(t, reviewer, http.StatusOK, "GET", "/api/review/submissions/"+itoa(ship), nil, &d)
	found := false
	for _, tl := range d.Lapse.Timelapses {
		found = found || tl.Visibility == "UNLISTED" && tl.Linked
	}
	if !found {
		t.Errorf("the reviewer sees %+v", d.Lapse.Timelapses)
	}

	// Syncing again links nothing new.
	var synced struct {
		Linked int `json:"linked"`
	}
	e.mustCall(t, user, http.StatusOK, "POST", "/api/lapse/sync", nil, &synced)
	if synced.Linked != 0 {
		t.Errorf("syncing again linked %d", synced.Linked)
	}

	// Once Lapse stops taking the token, it's put away; the link stays.
	fake.Revoke("UCON")
	if code := e.call(t, user, "POST", "/api/lapse/sync", nil, nil); code != http.StatusConflict {
		t.Errorf("syncing with a dead token: got %d, want 409", code)
	}
	e.mustCall(t, user, http.StatusOK, "GET", "/api/lapse", nil, &status)
	if status.Connected || !status.Expired {
		t.Errorf("after the token died: %+v", status)
	}
	var links int
	e.pool.QueryRow(context.Background(), "select count(*) from project_timelapses where project_id = $1", p.ID).Scan(&links)
	if links != 1 {
		t.Errorf("%d links after the token died, want 1", links)
	}

	// Disconnecting forgets it.
	e.mustCall(t, user, http.StatusNoContent, "DELETE", "/api/lapse/connection", nil, nil)
	e.mustCall(t, user, http.StatusOK, "GET", "/api/lapse", nil, &status)
	if status.Connected || status.Expired {
		t.Errorf("after disconnecting: %+v", status)
	}
}

func TestConnectLapseOnlyReturnsToThisSite(t *testing.T) {
	e := newEnv(t)
	e.withLapseConnect(t)
	user := e.newUser(t, "URET")
	for _, to := range []string{"//evil.example", "https://evil.example", "/api/lapse/sync", "/\\evil.example", "/\t/evil.example"} {
		if where := e.connectLapse(t, user, to, nil); where.Path != "/settings" {
			t.Errorf("return %q ended at %s", to, where)
		}
	}
	// Without an OAuth app it says so, and doesn't go to Lapse.
	e.api.Lapse = lapse.New(lapse.Config{BaseURL: "http://127.0.0.1:1"})
	res := e.browse(t, user, "GET", "/api/lapse/connect?return=/home", nil)
	if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/home?lapse=off") {
		t.Errorf("not set up: went to %q", loc)
	}
}

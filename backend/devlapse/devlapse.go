// Package devlapse fakes the two Lapse procedures Crossroads reads
// (lapse/), for dev mode, so nothing asks the real Lapse about made-up
// people.
//
//   - Every Hackatime project has two public timelapses, owned by the
//     Hackatime account asked about, and with a program key (as Lapse does
//     with admin:read) an unlisted one as well.
//   - A timelapse ID made of a Slack ID, an underscore and anything else
//     (U0123ABC_desk1) is an unlisted timelapse owned by that Slack ID, for
//     linking: link one with your own Slack ID, or someone else's to see it
//     refused. One with "_held" in it was withheld by Lapse's staff
//     (U0123ABC_held). An ID starting with "gone" is one Lapse doesn't have.
//   - "Connect Lapse" (OAuth) approves at once: Crossroads tells the fake
//     who's connecting (dev_slack) and their Hackatime projects
//     (dev_project), as the real Lapse knows by itself. Their published
//     timelapses are an unlisted one on each of those projects and one on no
//     project. Revoke makes their token stop working.
//
// The videos are a CC0 sample from MDN.
package devlapse

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
)

const sampleVideo = "https://interactive-examples.mdn.mozilla.net/media/cc0-videos/flower.mp4"

type Fake struct {
	mu     sync.Mutex
	owners map[string]owner // timelapses handed out by project, by ID
	// Connecting: what each code was issued for, and the PKCE challenge it
	// has to be redeemed with; tokens that stopped working; and the
	// timelapses handed out to people who connected, by ID.
	codes   map[string]grant
	revoked map[string]bool // by Slack ID
	mine    map[string]map[string]any
}

type owner struct{ hackatimeID, slackID string }

type grant struct {
	slack     string
	projects  []string
	challenge string
}

func New() *Fake {
	return &Fake{owners: map[string]owner{}, codes: map[string]grant{}, revoked: map[string]bool{}, mine: map[string]map[string]any{}}
}

func (f *Fake) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/api/hackatime/timelapsesForProject", f.forProject)
	r.Get("/api/timelapse/query", f.query)
	r.Get("/api/auth/authorize", f.authorize)
	r.Post("/api/auth/token", f.token)
	r.Get("/api/user/myself", f.myself)
	r.Get("/api/timelapse/myPublishedTimelapses", f.myTimelapses)
	return r
}

// Revoke makes the token of whoever connected with this Slack ID stop
// working, as a token does after 30 days.
func (f *Fake) Revoke(slackID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked[slackID] = true
}

// authorize approves straight away and sends them back with a code.
func (f *Fake) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || back.Scheme == "" || q.Get("code_challenge_method") != "S256" {
		http.Error(w, "bad authorize request", http.StatusBadRequest)
		return
	}
	code := fmt.Sprintf("devcode-%d", time.Now().UnixNano())
	f.mu.Lock()
	f.codes[code] = grant{slack: q.Get("dev_slack"), projects: q["dev_project"], challenge: q.Get("code_challenge")}
	delete(f.revoked, q.Get("dev_slack"))
	f.mu.Unlock()
	values := back.Query()
	values.Set("code", code)
	values.Set("state", q.Get("state"))
	back.RawQuery = values.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

// token redeems a code, checking the PKCE verifier against its challenge.
func (f *Fake) token(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	f.mu.Lock()
	g, ok := f.codes[r.PostForm.Get("code")]
	delete(f.codes, r.PostForm.Get("code"))
	f.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge || r.PostForm.Get("client_secret") == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{"message": "invalid_grant"})
		return
	}
	payload, _ := json.Marshal(g.projects)
	token := "devtoken." + g.slack + "." + base64.RawURLEncoding.EncodeToString(payload)
	json.NewEncoder(w).Encode(map[string]any{"access_token": token, "expires_in": 30 * 24 * 3600, "token_type": "Bearer", "scope": "user:read timelapse:read"})
}

// whose says whose a bearer token is, or "" (and answers 401) if nobody's.
func (f *Fake) whose(w http.ResponseWriter, r *http.Request) (slack string, projects []string) {
	parts := strings.SplitN(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".", 3)
	f.mu.Lock()
	revoked := len(parts) == 3 && f.revoked[parts[1]]
	f.mu.Unlock()
	if len(parts) != 3 || parts[0] != "devtoken" || parts[1] == "" || revoked {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]any{"code": "UNAUTHORIZED", "message": "Unauthorized"})
		return "", nil
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[2])
	json.Unmarshal(raw, &projects)
	return parts[1], projects
}

func (f *Fake) myself(w http.ResponseWriter, r *http.Request) {
	slack, _ := f.whose(w, r)
	if slack == "" {
		return
	}
	write(w, map[string]any{"user": map[string]any{"id": "lapse-" + slack, "handle": strings.ToLower(slack)}})
}

// myTimelapses is an unlisted timelapse on each of their Hackatime projects
// and one on none, all in one page.
func (f *Fake) myTimelapses(w http.ResponseWriter, r *http.Request) {
	slack, projects := f.whose(w, r)
	if slack == "" {
		return
	}
	out := []map[string]any{}
	for i, project := range append(projects, "") {
		h := fnv.New32a()
		fmt.Fprintf(h, "%s/%s/mine", slack, project)
		id := fmt.Sprintf("devu%08d", h.Sum32()%1e8)
		name, hkt := project+", unlisted session", any(project)
		if project == "" {
			name, hkt = "Not on a Hackatime project", nil
		}
		created := time.Now().Add(-time.Duration(2+i) * 24 * time.Hour).Truncate(time.Hour)
		t := timelapse(id, name, "UNLISTED", created, 3600, owner{slackID: slack}, "")
		t["private"] = map[string]any{"hackatimeProject": hkt}
		f.mu.Lock()
		f.mine[id] = t
		f.mu.Unlock()
		out = append(out, t)
	}
	write(w, map[string]any{"timelapses": out, "nextCursor": nil})
}

func (f *Fake) forProject(w http.ResponseWriter, r *http.Request) {
	hkt, project := r.URL.Query().Get("hackatimeUserId"), r.URL.Query().Get("projectKey")
	keyed := strings.HasPrefix(r.Header.Get("Authorization"), "Bearer pk_lapse_")
	var out []map[string]any
	for i := range 3 {
		if i == 2 && !keyed {
			break
		}
		h := fnv.New32a()
		fmt.Fprintf(h, "%s/%s/%d", hkt, project, i)
		id := fmt.Sprintf("dev%09d", h.Sum32()%1e9)
		f.mu.Lock()
		f.owners[id] = owner{hackatimeID: hkt}
		f.mu.Unlock()
		// Sessions in the last fortnight: 2h and 45m public, 1h30m unlisted.
		created := time.Now().Add(-time.Duration([]int{3, 9, 5}[i]) * 24 * time.Hour).Truncate(time.Hour)
		out = append(out, timelapse(id, fmt.Sprintf("%s, session %d", project, i+1), []string{"PUBLIC", "PUBLIC", "UNLISTED"}[i], created, []int{7200, 2700, 5400}[i], owner{hackatimeID: hkt}, ""))
	}
	write(w, map[string]any{"count": len(out), "timelapses": out})
}

func (f *Fake) query(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	f.mu.Lock()
	o, known := f.owners[id]
	t, theirs := f.mine[id]
	f.mu.Unlock()
	if theirs {
		// As anyone sees it: without the owner's private fields.
		public := map[string]any{}
		for k, v := range t {
			if k != "private" {
				public[k] = v
			}
		}
		write(w, map[string]any{"timelapse": public})
		return
	}
	blocker := ""
	switch {
	case known:
	case strings.HasPrefix(id, "gone"):
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "NOT_FOUND", "message": "Couldn't find that timelapse!"})
		return
	case strings.Contains(id, "_"):
		o = owner{slackID: id[:strings.Index(id, "_")]}
		if strings.Contains(id, "_held") {
			blocker = "This timelapse was withheld by Lapse staff."
		}
	default:
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "NOT_FOUND", "message": "Couldn't find that timelapse!"})
		return
	}
	created := time.Now().Add(-48 * time.Hour).Truncate(time.Hour)
	write(w, map[string]any{"timelapse": timelapse(id, "Soldering the board", "UNLISTED", created, 5400, o, blocker)})
}

func timelapse(id, name, visibility string, created time.Time, seconds int, o owner, blocker string) map[string]any {
	var hkt, slack, block any
	if o.hackatimeID != "" {
		hkt = o.hackatimeID
	}
	if o.slackID != "" {
		slack = o.slackID
	}
	if blocker != "" {
		block = blocker
	}
	return map[string]any{
		"id": id, "name": name, "description": "", "visibility": visibility,
		"createdAt": created.UnixMilli(), "duration": seconds, "isDraft": false, "comments": []any{},
		"playbackUrl": sampleVideo, "downloadUrl": sampleVideo, "thumbnailUrl": nil, "blocker": block,
		"owner": map[string]any{"id": "devowner", "handle": "dev-maker", "displayName": "Dev Maker", "hackatimeId": hkt, "slackId": slack},
	}
}

func write(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": data})
}

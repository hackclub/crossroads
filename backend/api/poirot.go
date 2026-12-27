package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"

	"github.com/scherepi/crossroads-backend/db"
	"github.com/scherepi/crossroads-backend/lapse"
	"github.com/scherepi/crossroads-backend/respond"
)

var poirotLapseID = regexp.MustCompile(`^[0-9a-f-]{36}$`)

func (a *API) poirotReviewEnabled(w http.ResponseWriter, r *http.Request) (bool, bool) {
	settings, err := a.Queries.GetReviewSettings(r.Context())
	if err != nil {
		respond.ServerError(w, r, err)
		return false, false
	}
	return settings.PoirotEnabled, true
}

func respondPoirotDisabled(w http.ResponseWriter) {
	respond.JSON(w, http.StatusOK, struct {
		Items    []json.RawMessage `json:"items"`
		Disabled bool              `json:"disabled"`
	}{[]json.RawMessage{}, true})
}

// reviewPoirotLapses is GET /review/poirot[?limit=100]: the newest Poirot
// analyses, for reviewers.
func (a *API) reviewPoirotLapses(w http.ResponseWriter, r *http.Request) {
	enabled, ok := a.poirotReviewEnabled(w, r)
	if !ok {
		return
	}
	if !enabled {
		respondPoirotDisabled(w)
		return
	}
	limit, ok := queryInt(w, r, "limit", 100, 1, 200)
	if !ok {
		return
	}
	a.respondPoirot(w, r, func(ctx context.Context) (json.RawMessage, error) {
		return a.Lapse.PoirotLapses(ctx, limit)
	})
}

// reviewPoirotLookup is GET /review/poirot/lookup?url=...: the Poirot
// analyses for specific video URLs, for reviewers. Unlike the global list,
// this still finds a ship's analyses when Poirot has more than its newest 200.
func (a *API) reviewPoirotLookup(w http.ResponseWriter, r *http.Request) {
	enabled, ok := a.poirotReviewEnabled(w, r)
	if !ok {
		return
	}
	if !enabled {
		respondPoirotDisabled(w)
		return
	}
	wanted := map[string]bool{}
	urls := make([]string, 0, 4)
	for _, raw := range r.URL.Query()["url"] {
		u := strings.TrimSpace(raw)
		if u == "" || wanted[u] {
			continue
		}
		if len(u) > 4096 || (!strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://")) {
			respond.Error(w, http.StatusUnprocessableEntity, "Every url has to be an http(s) video URL.")
			return
		}
		wanted[u] = true
		urls = append(urls, u)
	}
	if len(urls) == 0 {
		respond.Error(w, http.StatusUnprocessableEntity, "Give at least one video url to look up.")
		return
	}
	if len(urls) > 50 {
		respond.Error(w, http.StatusUnprocessableEntity, "Give at most 50 video urls at a time.")
		return
	}
	a.respondPoirot(w, r, func(ctx context.Context) (json.RawMessage, error) {
		data, err := a.Lapse.PoirotLapsesByURLs(ctx, urls)
		if err != nil {
			return nil, err
		}
		return filterPoirotItems(data, wanted), nil
	})
}

// filterPoirotItems keeps only the analyses for the requested URLs. Poirot
// filters these itself; this also guards against an older Poirot that ignores
// video_url and answers with its newest list.
func filterPoirotItems(data json.RawMessage, wanted map[string]bool) json.RawMessage {
	var envelope struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return data
	}
	items := make([]json.RawMessage, 0, len(envelope.Items))
	for _, raw := range envelope.Items {
		var item struct {
			VideoURL  string `json:"video_url"`
			Link      string `json:"link"`
			SourceURL string `json:"source_url"`
		}
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		if wanted[item.VideoURL] || wanted[item.Link] || wanted[item.SourceURL] {
			items = append(items, raw)
		}
	}
	out, err := json.Marshal(struct {
		Items []json.RawMessage `json:"items"`
	}{items})
	if err != nil {
		return data
	}
	return out
}

// reviewPoirotLapse is GET /review/poirot/{lapseID}: one Poirot analysis's
// full data, for reviewers.
func (a *API) reviewPoirotLapse(w http.ResponseWriter, r *http.Request) {
	enabled, ok := a.poirotReviewEnabled(w, r)
	if !ok {
		return
	}
	if !enabled {
		respond.Error(w, http.StatusServiceUnavailable, "Poirot is turned off for review.")
		return
	}
	id := chi.URLParam(r, "lapseID")
	if !poirotLapseID.MatchString(id) {
		respond.Error(w, http.StatusNotFound, "Poirot doesn't have an analysis with that ID.")
		return
	}
	a.respondPoirot(w, r, func(ctx context.Context) (json.RawMessage, error) {
		return a.Lapse.PoirotLapse(ctx, id)
	})
}

func (a *API) respondPoirot(w http.ResponseWriter, r *http.Request, fetch func(context.Context) (json.RawMessage, error)) {
	if a.Lapse == nil {
		respond.Error(w, http.StatusServiceUnavailable, "Poirot isn't set up on this server.")
		return
	}
	data, err := fetch(r.Context())
	switch {
	case errors.Is(err, lapse.ErrPoirotNotFound):
		respond.Error(w, http.StatusNotFound, "Poirot doesn't have an analysis with that ID.")
	case err != nil:
		log.Printf("reading Poirot data: %v", err)
		respond.Error(w, http.StatusBadGateway, "Couldn't read Poirot data. Try again in a minute.")
	default:
		respond.JSON(w, http.StatusOK, data)
	}
}

// adminSendAllLapsesToPoirot is POST /admin/poirot/lapses: asks Lapse for
// every project's timelapses (the public ones on its Hackatime projects and
// every linked one) and sends their playback URLs to Poirot for processing.
func (a *API) adminSendAllLapsesToPoirot(w http.ResponseWriter, r *http.Request) {
	if a.Lapse == nil {
		respond.Error(w, http.StatusServiceUnavailable, "Lapse isn't set up on this server.")
		return
	}
	ctx := r.Context()

	tracked, err := a.Queries.ListTrackedProjects(ctx)
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	linked, err := a.Queries.ListAllProjectTimelapses(ctx)
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}

	var (
		mu       sync.Mutex
		byID     = map[string]string{} // timelapse ID -> playback URL
		failures int
		firstErr error
	)
	collect := func(t lapse.Timelapse) {
		if t.PlaybackURL == "" {
			return
		}
		mu.Lock()
		byID[t.ID] = t.PlaybackURL
		mu.Unlock()
	}
	fail := func(err error) {
		if errors.Is(err, context.Canceled) {
			return
		}
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		failures++
		mu.Unlock()
	}

	// Ask Lapse for each timelapse a few at a time, so one admin click doesn't
	// open hundreds of connections at once.
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	ask := func(fn func()) {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			fn()
		})
	}

	// Linked timelapses include unlisted ones Lapse won't list by project.
	for _, l := range linked {
		ask(func() {
			t, err := a.Lapse.Get(ctx, l.LapseID)
			if errors.Is(err, lapse.ErrNotFound) {
				return
			}
			if err != nil {
				fail(err)
				return
			}
			collect(t)
		})
	}

	// Public timelapses on every project's linked Hackatime projects. Look
	// each person's Hackatime account number up once, however many projects
	// they have.
	type userIDCache struct {
		once sync.Once
		id   string
	}
	var (
		idsMu sync.Mutex
		ids   = map[string]*userIDCache{}
	)
	hackatimeUserID := func(slackID string) string {
		idsMu.Lock()
		c := ids[slackID]
		if c == nil {
			c = &userIDCache{}
			ids[slackID] = c
		}
		idsMu.Unlock()
		c.once.Do(func() {
			slack := slackID
			c.id = a.hackatimeUserID(ctx, db.User{SlackID: &slack})
		})
		return c.id
	}
	type projectKey struct{ slackID, hackatimeProject string }
	seen := map[projectKey]bool{}
	for _, project := range tracked {
		for _, hackatimeProject := range project.HackatimeProjects {
			key := projectKey{project.SlackID, hackatimeProject}
			if seen[key] {
				continue
			}
			seen[key] = true
			ask(func() {
				id := hackatimeUserID(project.SlackID)
				if id == "" {
					return
				}
				found, err := a.Lapse.ForProject(ctx, id, hackatimeProject)
				if err != nil {
					fail(err)
					return
				}
				for _, t := range found {
					collect(t)
				}
			})
		}
	}
	wg.Wait()

	if firstErr != nil {
		log.Printf("asking Lapse for all lapses: %d failed: %v", failures, firstErr)
	}
	idsList := make([]string, 0, len(byID))
	for id := range byID {
		idsList = append(idsList, id)
	}
	slices.Sort(idsList)
	urls := make([]string, 0, len(idsList))
	for _, id := range idsList {
		urls = append(urls, byID[id])
	}
	if len(urls) == 0 {
		if failures > 0 {
			respond.Error(w, http.StatusBadGateway, "Couldn't ask Lapse about the timelapses. Try again in a minute.")
			return
		}
		respond.JSON(w, http.StatusOK, struct {
			Lapses int `json:"lapses"`
			Failed int `json:"failed"`
		}{0, 0})
		return
	}
	if err := a.Lapse.SendLapsesForProcessing(ctx, lapse.LapseList{TimelapsesPlaybackURL: urls}); err != nil {
		log.Printf("sending all lapses to poirot: %v", err)
		respond.Error(w, http.StatusBadGateway, "Couldn't send the lapses to Poirot. Try again in a minute.")
		return
	}
	respond.JSON(w, http.StatusOK, struct {
		Lapses int `json:"lapses"`
		Failed int `json:"failed"`
	}{len(urls), failures})
}

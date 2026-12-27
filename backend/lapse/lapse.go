// Package lapse reads timelapses from Lapse (lapse.hackclub.com), Hack
// Club's time tracker that records the screen. Published timelapses are
// public or unlisted, and anyone with an unlisted one's ID can read it, so
// no key is needed: a project's public timelapses are found through its
// Hackatime project, and its maker links unlisted ones themselves.
//
// With a program key (pk_lapse_..., made by Lapse's admins) that has the
// timelapse:read and admin:read scopes, Lapse lists a Hackatime project's
// unlisted timelapses too, so nobody has to link them.
//
// When someone publishes a timelapse onto a Hackatime project, Lapse sends
// its time to Hackatime as heartbeats (language "Lapse", category
// "timelapsing"), so that time is already in the project's Hackatime time.
// A timelapse's Duration is the time it tracked, from its screenshots (gaps
// of up to 2 minutes count), not how long its video is.
//
// See github.com/hackclub/lapse: packages/api/src/contracts.
package lapse

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrNotFound means Lapse has no published timelapse with that ID that we
// may see: a draft, a deleted one, or one still rendering.
var ErrNotFound = errors.New("Lapse has no published timelapse with that ID")

// ErrPoirotNotFound means Poirot has no analysis with that ID.
var ErrPoirotNotFound = errors.New("Poirot has no analysis with that ID")

type Config struct {
	BaseURL      string // the API; defaults to https://api.lapse.hackclub.com
	PoirotURL    string // https://poirot.k.hackclub.dev/
	PoirotSecret string
	WebURL       string // the site, for links; defaults to https://lapse.hackclub.com
	// Optional: a program key with timelapse:read and admin:read, so
	// ForProject lists unlisted timelapses too.
	ProgramKey string
}

type Client struct {
	baseURL, webURL, poirotURL, poirotSecret string
	programKey                               string
	http                                     *http.Client
}

func New(cfg Config) *Client {
	return &Client{
		baseURL:      strings.TrimRight(cmp.Or(cfg.BaseURL, "https://api.lapse.hackclub.com/"), "/"),
		poirotURL:    strings.TrimRight(cmp.Or(cfg.PoirotURL, "https://poirot.k.hackclub.dev/"), "/"),
		poirotSecret: cfg.PoirotSecret,
		webURL:       strings.TrimRight(cmp.Or(cfg.WebURL, "https://lapse.hackclub.com"), "/"),
		programKey:   strings.TrimSpace(cfg.ProgramKey),
		http:         &http.Client{Timeout: 15 * time.Second},
	}
}

// ListsUnlisted says whether ForProject finds unlisted timelapses as well
// as public ones: whether there's a program key.
func (c *Client) ListsUnlisted() bool { return c.programKey != "" }

// Timelapse is a published timelapse.
type Timelapse struct {
	ID          string
	Name        string
	Description string
	// PUBLIC, UNLISTED or FAILED_PROCESSING.
	Visibility string
	CreatedAt  time.Time
	// Seconds tracked, from its screenshots.
	Seconds int
	// An MP4 file; empty while it's still rendering.
	PlaybackURL  string
	ThumbnailURL string
	// Set when Lapse's staff withheld it, with what to show instead.
	Blocker string
	Owner   Owner
}

type Owner struct {
	ID          string
	Handle      string
	DisplayName string
	HackatimeID string // empty if Lapse doesn't know it
	SlackID     string
}

type LapseList struct {
	TimelapsesPlaybackURL []string `json:"timelapses"`
}

// URL is the timelapse's page on Lapse.
func (c *Client) URL(id string) string { return c.webURL + "/timelapse/" + url.PathEscape(id) }

// ForProject returns someone's timelapses on one of their Hackatime projects,
// by their Hackatime account number and the project's exact name. Without a
// program key Lapse only returns the public ones; with one, unlisted ones too
// (and ones still rendering, with no playback URL yet).
func (c *Client) ForProject(ctx context.Context, hackatimeUserID, project string) ([]Timelapse, error) {
	var data struct {
		Timelapses []timelapseJSON `json:"timelapses"`
	}
	err := c.get(ctx, "/api/hackatime/timelapsesForProject", url.Values{
		"hackatimeUserId": {hackatimeUserID},
		"projectKey":      {project},
	}, &data)
	if errors.Is(err, ErrNotFound) {
		// A Hackatime account Lapse has never seen.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]Timelapse, 0, len(data.Timelapses))
	for _, t := range data.Timelapses {
		out = append(out, t.timelapse())
	}
	return out, nil
}

// Get returns a published timelapse by its ID, public or unlisted.
func (c *Client) Get(ctx context.Context, id string) (Timelapse, error) {
	var data struct {
		Timelapse timelapseJSON `json:"timelapse"`
	}
	if err := c.get(ctx, "/api/timelapse/query", url.Values{"id": {id}}, &data); err != nil {
		return Timelapse{}, err
	}
	return data.Timelapse.timelapse(), nil
}

// idPattern is a Lapse ID: a 12-character nanoid.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{6,32}$`)

// ParseID takes a timelapse's link (lapse.hackclub.com/timelapse/<id>) or
// bare ID and returns the ID, or "" if it's neither.
func ParseID(s string) string {
	s = strings.TrimSpace(s)
	if idPattern.MatchString(s) {
		return s
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Hostname() != "lapse.hackclub.com" && u.Hostname() != "www.lapse.hackclub.com") {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] != "timelapse" || !idPattern.MatchString(parts[1]) {
		return ""
	}
	return parts[1]
}

type timelapseJSON struct {
	ID           string  `json:"id"`
	CreatedAt    float64 `json:"createdAt"` // epoch ms
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	Visibility   string  `json:"visibility"`
	PlaybackURL  *string `json:"playbackUrl"`
	ThumbnailURL *string `json:"thumbnailUrl"`
	Blocker      *string `json:"blocker"`
	Duration     float64 `json:"duration"`
	Owner        struct {
		ID          string  `json:"id"`
		Handle      string  `json:"handle"`
		DisplayName string  `json:"displayName"`
		HackatimeID *string `json:"hackatimeId"`
		SlackID     *string `json:"slackId"`
	} `json:"owner"`
}

func (t timelapseJSON) timelapse() Timelapse {
	return Timelapse{
		ID:           t.ID,
		Name:         t.Name,
		Description:  t.Description,
		Visibility:   t.Visibility,
		CreatedAt:    time.UnixMilli(int64(t.CreatedAt)).UTC(),
		Seconds:      int(t.Duration),
		PlaybackURL:  deref(t.PlaybackURL),
		ThumbnailURL: deref(t.ThumbnailURL),
		Blocker:      deref(t.Blocker),
		Owner: Owner{
			ID:          t.Owner.ID,
			Handle:      t.Owner.Handle,
			DisplayName: t.Owner.DisplayName,
			HackatimeID: deref(t.Owner.HackatimeID),
			SlackID:     deref(t.Owner.SlackID),
		},
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// get calls a Lapse procedure and unwraps its {ok, data} envelope into out,
// with the program key if there is one.
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if c.programKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.programKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("lapse: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("lapse: %w", err)
	}
	var envelope struct {
		OK      bool            `json:"ok"`
		Data    json.RawMessage `json:"data"`
		Error   string          `json:"error"`
		Message string          `json:"message"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("lapse: %s answered %d, not JSON", path, resp.StatusCode)
	}
	if !envelope.OK {
		if envelope.Error == "NOT_FOUND" || resp.StatusCode == http.StatusNotFound {
			return ErrNotFound
		}
		return fmt.Errorf("lapse: %s: %s", cmp.Or(envelope.Error, resp.Status), envelope.Message)
	}
	if err := json.Unmarshal(envelope.Data, out); err != nil {
		return fmt.Errorf("lapse: %s: %w", path, err)
	}
	return nil
}

// SendLapsesForProcessing sends playback URLs to Poirot for external
// processing.
func (c *Client) SendLapsesForProcessing(ctx context.Context, report LapseList) error {
	reportJSON, err := json.Marshal(report)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.poirotURL+"/processLapses", bytes.NewReader(reportJSON))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.poirotSecret)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("lapse: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("lapse: %w", err)
	}
	body = bytes.TrimSpace(body)
	var envelope struct {
		OK      *bool  `json:"ok"`
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	parsed := len(body) > 0 && json.Unmarshal(body, &envelope) == nil
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if parsed && (envelope.Message != "" || envelope.Error != "") {
			return fmt.Errorf("lapse: poirot answered %s: %s", resp.Status, cmp.Or(envelope.Message, envelope.Error))
		}
		return fmt.Errorf("lapse: poirot answered %s", resp.Status)
	}
	if len(body) == 0 {
		return nil
	}
	if !parsed {
		return fmt.Errorf("lapse: poirot answered %d, not JSON", resp.StatusCode)
	}
	if envelope.OK != nil && !*envelope.OK {
		return fmt.Errorf("lapse: %s: %s", cmp.Or(envelope.Error, "poirot error"), envelope.Message)
	}
	return nil
}

// PoirotLapses returns the newest Poirot analyses, as the JSON Poirot sent
// ({"items": [...]}).
func (c *Client) PoirotLapses(ctx context.Context, limit int) (json.RawMessage, error) {
	return c.poirotGet(ctx, "/processLapses", url.Values{"limit": {strconv.Itoa(limit)}})
}

// PoirotLapsesByURLs returns the Poirot analyses for specific video URLs, as
// the JSON Poirot sent ({"items": [...]}). Poirot filters by video_url instead
// of returning its newest global list.
func (c *Client) PoirotLapsesByURLs(ctx context.Context, urls []string) (json.RawMessage, error) {
	query := url.Values{}
	for _, u := range urls {
		query.Add("video_url", u)
	}
	return c.poirotGet(ctx, "/processLapses", query)
}

// PoirotLapse returns one Poirot analysis's full JSON.
func (c *Client) PoirotLapse(ctx context.Context, id string) (json.RawMessage, error) {
	return c.poirotGet(ctx, "/processLapses/"+url.PathEscape(id), nil)
}

func (c *Client) poirotGet(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	endpoint := c.poirotURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.poirotSecret)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("lapse: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("lapse: %w", err)
	}
	body = bytes.TrimSpace(body)
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrPoirotNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var problem struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &problem) == nil && (problem.Message != "" || problem.Error != "") {
			return nil, fmt.Errorf("lapse: poirot answered %s: %s", resp.Status, cmp.Or(problem.Message, problem.Error))
		}
		return nil, fmt.Errorf("lapse: poirot answered %s", resp.Status)
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("lapse: poirot answered %d with no body", resp.StatusCode)
	}
	if !json.Valid(body) {
		return nil, fmt.Errorf("lapse: poirot answered %d, not JSON", resp.StatusCode)
	}
	return json.RawMessage(body), nil
}

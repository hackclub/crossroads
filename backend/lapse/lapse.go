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
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// ErrNotFound means Lapse has no published timelapse with that ID that we
// may see: a draft, a deleted one, or one still rendering.
var ErrNotFound = errors.New("Lapse has no published timelapse with that ID")

// ErrUnauthorized means Lapse refused someone's token: it ran out (they last
// 30 days, with no refresh) or was revoked. They have to connect again.
var ErrUnauthorized = errors.New("lapse: the token has run out or was revoked")

type Config struct {
	BaseURL string // the API; defaults to https://api.lapse.hackclub.com
	WebURL  string // the site, for links; defaults to https://lapse.hackclub.com
	// Optional: a program key with timelapse:read and admin:read, so
	// ForProject lists unlisted timelapses too.
	ProgramKey string
	// "Connect Lapse": a Lapse OAuth app's client, and where Lapse sends
	// people back to (registered on the app). Without an ID and secret,
	// connecting is off.
	ClientID, ClientSecret, RedirectURL string
}

type Client struct {
	baseURL, webURL string
	programKey      string
	clientID        string
	clientSecret    string
	redirectURL     string
	http            *http.Client
}

func New(cfg Config) *Client {
	return &Client{
		baseURL:    strings.TrimRight(cmp.Or(cfg.BaseURL, "https://api.lapse.hackclub.com"), "/"),
		webURL:     strings.TrimRight(cmp.Or(cfg.WebURL, "https://lapse.hackclub.com"), "/"),
		programKey: strings.TrimSpace(cfg.ProgramKey),
		clientID:   cfg.ClientID, clientSecret: cfg.ClientSecret, redirectURL: cfg.RedirectURL,
		http: &http.Client{Timeout: 15 * time.Second},
	}
}

// CanConnect says whether people can connect their Lapse accounts: whether
// there's an OAuth app.
func (c *Client) CanConnect() bool {
	return c.clientID != "" && c.clientSecret != "" && c.redirectURL != ""
}

// Scopes is what connecting asks for: who they are, and their timelapses.
const Scopes = "user:read timelapse:read"

// AuthorizeURL is Lapse's page for approving Crossroads, with PKCE: the
// verifier goes back in Exchange. extra is added to the query (dev mode's
// fake reads who's connecting from it).
func (c *Client) AuthorizeURL(state, verifier string, extra url.Values) string {
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id": {c.clientID}, "redirect_uri": {c.redirectURL}, "response_type": {"code"}, "scope": {Scopes},
		"state": {state}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	for k, v := range extra {
		q[k] = v
	}
	return c.baseURL + "/api/auth/authorize?" + q.Encode()
}

// Token is an access token from connecting.
type Token struct {
	AccessToken string
	ExpiresAt   time.Time
}

// Exchange trades the code Lapse sent back for an access token.
func (c *Client) Exchange(ctx context.Context, code, verifier string) (Token, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.redirectURL},
		"client_id": {c.clientID}, "client_secret": {c.clientSecret}, "code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/auth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return Token{}, fmt.Errorf("lapse: %w", err)
	}
	defer resp.Body.Close()
	// Not in Lapse's {ok, data} envelope: OAuth's own shape.
	var body struct {
		AccessToken string  `json:"access_token"`
		ExpiresIn   float64 `json:"expires_in"`
		Message     string  `json:"message"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil || resp.StatusCode != http.StatusOK || body.AccessToken == "" {
		return Token{}, fmt.Errorf("lapse: exchanging the code answered %s %s", resp.Status, body.Message)
	}
	expires := time.Now().Add(time.Duration(body.ExpiresIn) * time.Second)
	if body.ExpiresIn <= 0 {
		expires = time.Now().Add(30 * 24 * time.Hour)
	}
	return Token{AccessToken: body.AccessToken, ExpiresAt: expires}, nil
}

// Me is the Lapse account a token is for.
type Me struct {
	ID, Handle string
}

// Myself returns whose token it is.
func (c *Client) Myself(ctx context.Context, token string) (Me, error) {
	var data struct {
		User *struct {
			ID     string `json:"id"`
			Handle string `json:"handle"`
		} `json:"user"`
	}
	if err := c.call(ctx, "/api/user/myself", nil, token, &data); err != nil {
		return Me{}, err
	}
	if data.User == nil {
		return Me{}, ErrUnauthorized
	}
	return Me{ID: data.User.ID, Handle: data.User.Handle}, nil
}

// MyTimelapses returns every timelapse the token's owner has published,
// public and unlisted, newest first, with the Hackatime project each is on.
func (c *Client) MyTimelapses(ctx context.Context, token string) ([]Timelapse, error) {
	var out []Timelapse
	cursor := ""
	// 2,000 is far more than anyone records in an event.
	for range 20 {
		q := url.Values{"limit": {"100"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		var data struct {
			Timelapses []timelapseJSON `json:"timelapses"`
			NextCursor *string         `json:"nextCursor"`
		}
		if err := c.call(ctx, "/api/timelapse/myPublishedTimelapses", q, token, &data); err != nil {
			return nil, err
		}
		for _, t := range data.Timelapses {
			out = append(out, t.timelapse())
		}
		if data.NextCursor == nil || *data.NextCursor == "" {
			break
		}
		cursor = *data.NextCursor
	}
	return out, nil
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
	// The Hackatime project it's on. Only Lapse's answers to its owner
	// (MyTimelapses) say; empty otherwise, or if it isn't on one.
	HackatimeProject string
}

type Owner struct {
	ID          string
	Handle      string
	DisplayName string
	HackatimeID string // empty if Lapse doesn't know it
	SlackID     string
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
	Private *struct {
		HackatimeProject *string `json:"hackatimeProject"`
	} `json:"private"`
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
		HackatimeProject: func() string {
			if t.Private == nil {
				return ""
			}
			return deref(t.Private.HackatimeProject)
		}(),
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
	return c.call(ctx, path, query, c.programKey, out)
}

// call is get as whoever token is: someone who connected, the program key,
// or nobody ("").
func (c *Client) call(ctx context.Context, path string, query url.Values, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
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
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("lapse: %s answered %d, not JSON", path, resp.StatusCode)
	}
	if !envelope.OK && (envelope.Error == "EXPIRED" || envelope.Error == "UNAUTHORIZED") {
		return ErrUnauthorized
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

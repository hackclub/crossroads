package api

// "Connect Lapse", as Fallen does it (hackclub/fallen). Without a key, Lapse
// only lists a Hackatime project's public timelapses (lapse.go), so a maker
// signs in with Lapse once and Crossroads reads every timelapse they've
// published, unlisted ones too, and links the ones on each project's
// Hackatime projects into project_timelapses, where reviewers already look.
// The links are what reviewers need; the token (30 days, no refresh) is kept,
// encrypted, only to sync again when they ship and when a reviewer opens a
// ship. Once it runs out, the links stay and the site asks them to connect
// again.
//
// Routes (signed in): GET /lapse (status), GET /lapse/connect?return=/path
// (to Lapse), GET /lapse/callback (back from it), POST /lapse/sync,
// DELETE /lapse/connection.

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/scherepi/crossroads-backend/auth"
	"github.com/scherepi/crossroads-backend/db"
	"github.com/scherepi/crossroads-backend/lapse"
	"github.com/scherepi/crossroads-backend/respond"
)

const (
	lapseStateCookie  = "crossroads_lapse_state"
	lapseReturnCookie = "crossroads_lapse_return"
	// A sync that isn't asked for (shipping, a reviewer opening the ship)
	// waits this long after the last one.
	lapseSyncEvery = 10 * time.Minute
)

var errLapseNotConnected = errors.New("lapse isn't connected, or its token ran out")

// LapseTokenKey turns a secret into the key Lapse tokens are encrypted with
// in the database: LAPSE_TOKEN_KEY if it's set, or else the OAuth app's
// client secret.
func LapseTokenKey(secret string) []byte {
	sum := sha256.Sum256([]byte("crossroads lapse tokens\x00" + secret))
	return sum[:]
}

func (a *API) lapseCipher() (cipher.AEAD, error) {
	if len(a.LapseTokenKey) != 32 {
		return nil, errors.New("lapse: no token key")
	}
	block, err := aes.NewCipher(a.LapseTokenKey)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (a *API) sealLapse(plain string) ([]byte, error) {
	gcm, err := a.lapseCipher()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	return gcm.Seal(nonce, nonce, []byte(plain), nil), nil
}

func (a *API) openLapse(sealed []byte) (string, error) {
	gcm, err := a.lapseCipher()
	if err != nil {
		return "", err
	}
	if len(sealed) < gcm.NonceSize() {
		return "", errors.New("lapse token is too short")
	}
	plain, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
	if err != nil {
		return "", errors.New("can't decrypt the Lapse token: the key changed? Connect again")
	}
	return string(plain), nil
}

// lapseConnectable says whether people can connect Lapse here.
func (a *API) lapseConnectable() bool {
	return a.Lapse != nil && a.Lapse.CanConnect() && len(a.LapseTokenKey) == 32
}

// lapseState is the OAuth state for a connection started by userID: a random
// part and a MAC tying it to them, as hcbState is.
func (a *API) lapseState(userID int64, random string) string {
	mac := hmac.New(sha256.New, a.LapseTokenKey)
	fmt.Fprintf(mac, "lapse oauth state\x00%d\x00%s", userID, random)
	return random + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (a *API) lapseStateOK(userID int64, state string) bool {
	random, _, ok := strings.Cut(state, ".")
	return ok && random != "" && hmac.Equal([]byte(state), []byte(a.lapseState(userID, random)))
}

// lapseVerifier is the PKCE verifier for a state, so the state cookie is all
// the flow keeps (as Fallen does): 43 characters, as PKCE wants at least.
func (a *API) lapseVerifier(state string) string {
	mac := hmac.New(sha256.New, a.LapseTokenKey)
	fmt.Fprintf(mac, "lapse pkce\x00%s", state)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// safeReturn is a path on this site to go back to, or "/settings". Control
// characters are refused too: browsers drop tabs and newlines from a URL, so
// "/\t/evil.example" would become "//evil.example", another site.
func safeReturn(path string) string {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.HasPrefix(path, "/\\") || strings.HasPrefix(path, "/api/") ||
		strings.ContainsFunc(path, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "/settings"
	}
	return path
}

type lapseStatusJSON struct {
	// Whether connecting is set up on this server.
	Available bool `json:"available"`
	// Connected, with a token that still works.
	Connected bool `json:"connected"`
	// Connected once, but the token ran out or was revoked.
	Expired     bool       `json:"expired"`
	Handle      string     `json:"handle,omitempty"`
	ConnectedAt *time.Time `json:"connected_at,omitempty"`
	SyncedAt    *time.Time `json:"synced_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	// Whether one of their ships is waiting in the review queue, and how many
	// times they've shipped: the site asks them to connect right after their
	// first ship, and on a later visit while one waits.
	ShipInReview bool  `json:"ship_in_review"`
	Ships        int64 `json:"ships"`
	// The same for a hardware project, which is when a later visit asks:
	// hardware time has no editor plugin, so Lapse is how it's shown.
	HardwareInReview bool `json:"hardware_in_review"`
}

// usable says whether a connection's token can still be used.
func usable(c db.LapseConnection) bool {
	return c.AccessToken != nil && (c.ExpiresAt == nil || time.Now().Before(*c.ExpiresAt))
}

// GET /lapse
func (a *API) lapseStatus(w http.ResponseWriter, r *http.Request) {
	user := auth.User(r.Context())
	out := lapseStatusJSON{Available: a.lapseConnectable()}
	c, err := a.Queries.GetLapseConnection(r.Context(), user.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		respond.ServerError(w, r, err)
		return
	default:
		out.Connected, out.Expired = usable(c), !usable(c)
		out.Handle, out.ConnectedAt, out.SyncedAt, out.ExpiresAt = c.LapseHandle, &c.ConnectedAt, c.SyncedAt, c.ExpiresAt
	}
	if out.ShipInReview, err = a.Queries.HasShipInReview(r.Context(), user.ID); err != nil {
		respond.ServerError(w, r, err)
		return
	}
	if out.Ships, err = a.Queries.CountShipsForUser(r.Context(), user.ID); err != nil {
		respond.ServerError(w, r, err)
		return
	}
	if out.HardwareInReview, err = a.Queries.HasHardwareShipInReview(r.Context(), user.ID); err != nil {
		respond.ServerError(w, r, err)
		return
	}
	respond.JSON(w, http.StatusOK, out)
}

// GET /lapse/connect?return=/path, opened in the browser: off to Lapse to
// approve Crossroads.
func (a *API) lapseConnect(w http.ResponseWriter, r *http.Request) {
	user := auth.User(r.Context())
	if !a.lapseConnectable() {
		back := safeReturn(r.URL.Query().Get("return"))
		http.Redirect(w, r, back+lapseResultQuery(back, "off", 0), http.StatusFound)
		return
	}
	state := a.lapseState(user.ID, rand.Text())
	secure := strings.HasPrefix(a.PublicURL, "https://")
	for name, value := range map[string]string{lapseStateCookie: state, lapseReturnCookie: safeReturn(r.URL.Query().Get("return"))} {
		http.SetCookie(w, &http.Cookie{
			Name: name, Value: url.QueryEscape(value), Path: "/api/lapse/",
			MaxAge: int((10 * time.Minute).Seconds()), HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
		})
	}
	var extra url.Values
	if a.LapseDevHints {
		// Dev mode's fake Lapse (devlapse) has nobody to sign in as: it's
		// told who's connecting and their Hackatime projects.
		extra = url.Values{"dev_slack": {deref(user.SlackID)}}
		if names, err := a.Queries.ListLapseSyncProjects(r.Context(), user.ID); err == nil {
			for _, n := range names {
				extra.Add("dev_project", n.HackatimeProject)
			}
		}
	}
	http.Redirect(w, r, a.Lapse.AuthorizeURL(state, a.lapseVerifier(state), extra), http.StatusFound)
}

// lapseResultQuery is what's added to the return path to say how connecting
// went: ?lapse=connected&linked=3, or ?lapse=denied.
func lapseResultQuery(path, result string, linked int) string {
	q := url.Values{"lapse": {result}}
	if result == "connected" {
		q.Set("linked", strconv.Itoa(linked))
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return sep + q.Encode()
}

// GET /lapse/callback?code=...&state=..., where Lapse sends them back. It
// keeps the token, links their timelapses, and goes back where they started
// with how it went.
func (a *API) lapseCallback(w http.ResponseWriter, r *http.Request) {
	user := auth.User(r.Context())
	stateCookie, stateErr := r.Cookie(lapseStateCookie)
	back := "/settings"
	if c, err := r.Cookie(lapseReturnCookie); err == nil {
		if v, err := url.QueryUnescape(c.Value); err == nil {
			back = safeReturn(v)
		}
	}
	for _, name := range []string{lapseStateCookie, lapseReturnCookie} {
		http.SetCookie(w, &http.Cookie{Name: name, Path: "/api/lapse/", MaxAge: -1})
	}
	done := func(result string, linked int) {
		http.Redirect(w, r, back+lapseResultQuery(back, result, linked), http.StatusFound)
	}
	query := r.URL.Query()
	var state string
	if stateErr == nil {
		state, _ = url.QueryUnescape(stateCookie.Value)
	}
	switch {
	case !a.lapseConnectable():
		done("off", 0)
		return
	case state == "" || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(state)) != 1 || !a.lapseStateOK(user.ID, state):
		done("expired", 0)
		return
	case query.Get("error") != "":
		done("denied", 0)
		return
	}
	tok, err := a.Lapse.Exchange(r.Context(), query.Get("code"), a.lapseVerifier(state))
	if err != nil {
		log.Printf("lapse: exchanging the code for user %d: %v", user.ID, err)
		done("failed", 0)
		return
	}
	me, err := a.Lapse.Myself(r.Context(), tok.AccessToken)
	if err != nil {
		log.Printf("lapse: who the token is for, user %d: %v", user.ID, err)
		done("failed", 0)
		return
	}
	sealed, err := a.sealLapse(tok.AccessToken)
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	if _, err := a.Queries.UpsertLapseConnection(r.Context(), db.UpsertLapseConnectionParams{
		UserID: user.ID, LapseUserID: me.ID, LapseHandle: me.Handle, AccessToken: sealed, ExpiresAt: &tok.ExpiresAt,
	}); err != nil {
		respond.ServerError(w, r, err)
		return
	}
	linked, err := a.syncLapse(r.Context(), user.ID)
	if err != nil {
		// Connected all the same: shipping syncs again.
		log.Printf("lapse: first sync for user %d: %v", user.ID, err)
	}
	done("connected", linked)
}

// POST /lapse/sync: links any timelapses published since, now.
func (a *API) lapseSyncNow(w http.ResponseWriter, r *http.Request) {
	user := auth.User(r.Context())
	linked, err := a.syncLapse(r.Context(), user.ID)
	switch {
	case errors.Is(err, errLapseNotConnected):
		respond.Error(w, http.StatusConflict, "Connect Lapse first: your connection ran out or was never made.")
		return
	case err != nil:
		log.Printf("lapse: syncing for user %d: %v", user.ID, err)
		respond.Error(w, http.StatusBadGateway, "Couldn't ask Lapse for your timelapses. Try again in a minute.")
		return
	}
	respond.JSON(w, http.StatusOK, map[string]int{"linked": linked})
}

// DELETE /lapse/connection: forgets the token. The timelapses it linked stay,
// since reviewers may be watching them.
func (a *API) lapseDisconnect(w http.ResponseWriter, r *http.Request) {
	user := auth.User(r.Context())
	if _, err := a.Queries.DeleteLapseConnection(r.Context(), user.ID); err != nil {
		respond.ServerError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// syncLapse asks Lapse for every timelapse the person has published and links
// each one on a Hackatime project of theirs to that project. It returns how
// many it linked that weren't before. A token Lapse refuses is put away, and
// errLapseNotConnected returned.
func (a *API) syncLapse(ctx context.Context, userID int64) (int, error) {
	if a.Lapse == nil {
		return 0, errLapseNotConnected
	}
	c, err := a.Queries.GetLapseConnection(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !usable(c) {
		return 0, errLapseNotConnected
	}
	if err != nil {
		return 0, err
	}
	token, err := a.openLapse(c.AccessToken)
	if err != nil {
		return 0, err
	}
	timelapses, err := a.Lapse.MyTimelapses(ctx, token)
	if errors.Is(err, lapse.ErrUnauthorized) {
		if err := a.Queries.ExpireLapseConnection(ctx, userID); err != nil {
			return 0, err
		}
		return 0, errLapseNotConnected
	}
	if err != nil {
		return 0, err
	}
	projects, err := a.Queries.ListLapseSyncProjects(ctx, userID)
	if err != nil {
		return 0, err
	}
	byHackatime := map[string]int64{}
	for _, p := range projects {
		byHackatime[p.HackatimeProject] = p.ID
	}
	linked := 0
	counts := map[int64]int64{}
	for _, t := range timelapses {
		project, ok := byHackatime[t.HackatimeProject]
		if !ok || t.HackatimeProject == "" || t.Visibility == "FAILED_PROCESSING" {
			continue
		}
		if _, seen := counts[project]; !seen {
			if counts[project], err = a.Queries.CountProjectTimelapses(ctx, project); err != nil {
				return linked, err
			}
		}
		if counts[project] >= maxLinkedTimelapses {
			continue
		}
		n, err := a.Queries.AddSyncedTimelapse(ctx, db.AddSyncedTimelapseParams{LapseID: t.ID, ProjectID: project, UserID: userID})
		if err != nil {
			return linked, err
		}
		linked += int(n)
		counts[project] += n
	}
	if err := a.Queries.SetLapseSynced(ctx, userID); err != nil {
		return linked, err
	}
	return linked, nil
}

// syncLapseQuietly syncs if the person is connected and it's been a while,
// for when shipping or a reviewer opening a ship could use what's new. It
// never fails what called it: Lapse being down only logs. It says whether
// it linked anything.
func (a *API) syncLapseQuietly(ctx context.Context, userID int64) bool {
	if a.Lapse == nil {
		return false
	}
	c, err := a.Queries.GetLapseConnection(ctx, userID)
	if err != nil || !usable(c) || c.SyncedAt != nil && time.Since(*c.SyncedAt) < lapseSyncEvery {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	linked, err := a.syncLapse(ctx, userID)
	if err != nil && !errors.Is(err, errLapseNotConnected) {
		log.Printf("lapse: syncing for user %d: %v", userID, err)
	}
	return linked > 0
}

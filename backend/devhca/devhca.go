// Package devhca is a stand-in for Hack Club Auth, for trying the whole
// sign-in locally: the same redirect there and back, the same code exchange,
// and the same callback, with a page that asks who to be instead of one that
// checks. Anyone can sign in as anyone, so it's only mounted with DEV_MODE=1
// and DEV_HCA=1, which main.go refuses anywhere but a developer's machine.
//
// It keeps nothing. The code it hands out, and the access token traded for
// it, are just the made-up identity, encoded.
package devhca

import (
	"encoding/base64"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/scherepi/crossroads-backend/devhackatime"
)

// The backend's own callback. Sent as a path, so it works on whatever
// address the browser is using.
const callback = "/auth/hcacallback"

// Routes are mounted at /dev/hca.
func Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/oauth/authorize", authorize)
	r.Get("/oauth/approve", approve)
	r.Post("/oauth/token", token)
	r.Get("/api/v1/me", me)
	r.Get("/api/external/check", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"result": "verified_eligible"})
	})
	return r
}

var page = template.Must(template.New("").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>DEMO sign-in (not Hack Club Auth)</title>
<style>
	* { box-sizing: border-box }
	body { margin: 0; min-height: 100vh; display: grid; place-items: center; padding: 24px 16px; font: 17px/1.45 system-ui, sans-serif; background: #17101f; color: #f3eefc }
	main { width: min(480px, 100%); padding: 28px; background: #251b38; border: 2px dashed #a58bea; border-radius: 16px }
	b.tag { display: inline-block; padding: 2px 10px; background: #a58bea; color: #17101f; border-radius: 6px }
	h1 { margin: 14px 0 6px; font-size: 26px; line-height: 1.2 } p { margin: 0 0 18px; color: #cfc3e6 }
	label, legend { font-weight: 600 } fieldset { margin: 18px 0; padding: 0; border: 0 }
	input[type=text] { display: block; width: 100%; margin-top: 6px; padding: 11px 12px; font: inherit; color: #fff; background: #17101f; border: 1px solid #6f58a8; border-radius: 8px }
	fieldset label { display: flex; gap: 10px; padding: 8px 0; font-weight: 400 } input[type=radio] { margin-top: 5px; accent-color: #a58bea }
	small { display: block; color: #cfc3e6 }
	button { padding: 11px 20px; font: inherit; font-weight: 600; color: #17101f; background: #c9b6fb; border: 0; border-radius: 8px; cursor: pointer }
	a { color: #cfc3e6; margin-left: 16px } :focus-visible { outline: 3px solid #fff; outline-offset: 2px }
</style>
<main>
	<b class="tag">DEMO</b>
	<h1>This isn't Hack Club Auth</h1>
	<p>It stands in for it on this test server. No password, no email. Make up a name: each name is its own account.</p>
	<form action="/dev/hca/oauth/approve">
		<input type="hidden" name="state" value="{{.State}}">
		<label>First name <input type="text" name="name" value="Robin" required maxlength="30" pattern="[A-Za-z][A-Za-z0-9 \-]*" autofocus></label>
		<fieldset>
			<legend>Their Hack Club account</legend>
			<label><input type="radio" name="as" value="noht" checked><span>Has Slack, no Hackatime yet<small>The usual new person</small></span></label>
			<label><input type="radio" name="as" value="ready"><span>Has Slack and Hackatime<small>With some coding time already</small></span></label>
			<label><input type="radio" name="as" value="noslack"><span>No Slack linked yet<small>Sign in again with the same name to link it</small></span></label>
		</fieldset>
		<button>Sign in</button><a href="{{.Cancel}}">Cancel</a>
	</form>
</main></html>`))

func authorize(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	page.Execute(w, map[string]string{
		"State":  state,
		"Cancel": callback + "?" + url.Values{"error": {"access_denied"}, "state": {state}}.Encode(),
	})
}

var notLetters = regexp.MustCompile(`[^a-z0-9]+`)

func approve(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	name := strings.TrimSpace(q.Get("name"))
	slug := strings.Trim(notLetters.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if slug == "" || len(name) > 30 {
		http.Error(w, "Go back and give a name with letters in it.", http.StatusBadRequest)
		return
	}
	id := strings.ToUpper(strings.ReplaceAll(slug, "-", ""))
	slackID := "UDEMO" + id
	switch q.Get("as") {
	case "noht":
		slackID = devhackatime.NoAccount + id
	case "noslack":
		slackID = ""
	}
	identity, _ := json.Marshal(map[string]any{
		"id": "demo-" + slug, "first_name": name, "last_name": "Demo", "primary_email": slug + "@demo.localhost",
		"slack_id": slackID, "verification_status": "verified", "ysws_eligible": true, "birthday": "2010-06-15",
	})
	code := base64.RawURLEncoding.EncodeToString(identity)
	http.Redirect(w, r, callback+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), http.StatusFound)
}

func token(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"access_token": r.PostFormValue("code"), "token_type": "Bearer", "expires_in": 3600})
}

func me(w http.ResponseWriter, r *http.Request) {
	identity, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if err != nil || !json.Valid(identity) {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	writeJSON(w, map[string]any{"identity": json.RawMessage(identity)})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

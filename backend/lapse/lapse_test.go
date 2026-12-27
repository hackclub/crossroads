package lapse

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseID(t *testing.T) {
	for in, want := range map[string]string{
		"https://lapse.hackclub.com/timelapse/8DGAm6y2ozij":   "8DGAm6y2ozij",
		"lapse.hackclub.com/timelapse/8DGAm6y2ozij/":          "8DGAm6y2ozij",
		"https://lapse.hackclub.com/timelapse/8DGAm6y2ozij?x": "8DGAm6y2ozij",
		"  8DGAm6y2ozij ": "8DGAm6y2ozij",
		"https://evil.example.com/timelapse/8DGAm6y2ozij": "",
		"https://lapse.hackclub.com/user/8DGAm6y2ozij":    "",
		"https://lapse.hackclub.com/timelapse/a/b":        "",
		"":                  "",
		"not a link at all": "",
	} {
		if got := ParseID(in); got != want {
			t.Errorf("ParseID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSendLapsesForProcessing(t *testing.T) {
	var (
		method, contentType, path string
		body                      LapseList
		status                    = http.StatusOK
		response                  = `{"ok":true}`
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, contentType, path = r.Method, r.Header.Get("Content-Type"), r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decoding body: %v", err)
		}
		w.WriteHeader(status)
		io.WriteString(w, response)
	}))
	defer server.Close()
	client := New(Config{PoirotURL: server.URL})

	want := []string{"https://example.com/one.mp4", "https://example.com/two.mp4"}
	if err := client.SendLapsesForProcessing(context.Background(), LapseList{TimelapsesPlaybackURL: want}); err != nil {
		t.Fatalf("sending: %v", err)
	}
	if method != http.MethodPost || contentType != "application/json" || path != "/processLapses" {
		t.Errorf("got %s %s with Content-Type %q", method, path, contentType)
	}
	if len(body.TimelapsesPlaybackURL) != len(want) || body.TimelapsesPlaybackURL[0] != want[0] || body.TimelapsesPlaybackURL[1] != want[1] {
		t.Errorf("body: %+v", body)
	}

	// An empty 2xx response is success too.
	status, response = http.StatusNoContent, ""
	if err := client.SendLapsesForProcessing(context.Background(), LapseList{}); err != nil {
		t.Errorf("204: %v", err)
	}

	// A failed response returns the server's message.
	status, response = http.StatusBadRequest, `{"ok":false,"message":"bad lapses"}`
	if err := client.SendLapsesForProcessing(context.Background(), LapseList{}); err == nil {
		t.Error("400: got nil error")
	}
}

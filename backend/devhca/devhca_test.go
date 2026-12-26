package devhca

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/scherepi/crossroads-backend/hca"
)

// The real client signs someone in through the stand-in.
func TestSigningInThroughTheRealClient(t *testing.T) {
	r := chi.NewRouter()
	r.Mount("/dev/hca", Routes())
	server := httptest.NewServer(r)
	defer server.Close()
	client := hca.New(hca.Config{ClientID: "x", ClientSecret: "y", BaseURL: server.URL + "/dev/hca", AuthorizeURL: "/dev/hca/oauth/authorize"})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", client.AuthorizeURL("s1"), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("the sign-in page: %d", rec.Code)
	}
	for as, slack := range map[string]string{"ready": "UDEMOADALOVE", "noht": "UDEMONOHTADALOVE", "noslack": ""} {
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", "/dev/hca/oauth/approve?state=s1&name=Ada+Love&as="+as, nil))
		to, err := url.Parse(rec.Header().Get("Location"))
		if err != nil || to.Host != "" || to.Path != callback || to.Query().Get("state") != "s1" {
			t.Fatalf("sent to %q", rec.Header().Get("Location"))
		}
		who, err := client.IdentityFromCode(context.Background(), to.Query().Get("code"))
		if err != nil {
			t.Fatal(err)
		}
		if who.ID != "demo-ada-love" || who.FirstName != "Ada Love" || who.SlackID != slack {
			t.Errorf("%s: %+v", as, who)
		}
	}
}

package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ayMissouri/watchlist-go.git/internal/auth"
)

func TestTVLoginFlow(t *testing.T) {
	auth.InitDiscord()
	h := &AuthHandler{}

	rec := httptest.NewRecorder()
	h.TVStart(rec, httptest.NewRequest(http.MethodPost, "/auth/tv", nil))
	var start struct{ Code, Secret string }
	if err := json.NewDecoder(rec.Body).Decode(&start); err != nil || len(start.Code) != 8 || start.Secret == "" {
		t.Fatalf("start: %v %+v", err, start)
	}

	poll := func(code, secret string) int {
		rec := httptest.NewRecorder()
		body := `{"code":"` + code + `","secret":"` + secret + `"}`
		h.TVPoll(rec, httptest.NewRequest(http.MethodPost, "/auth/tv/poll", strings.NewReader(body)))
		return rec.Code
	}
	if c := poll(start.Code, start.Secret); c != http.StatusAccepted {
		t.Fatalf("pending poll: %d", c)
	}
	if c := poll(start.Code, "wrong"); c != http.StatusNotFound {
		t.Fatalf("wrong secret: %d", c)
	}

	typed := strings.ToLower(start.Code[:4] + "-" + start.Code[4:])
	rec = httptest.NewRecorder()
	h.Login(rec, httptest.NewRequest(http.MethodGet, "/auth/login?tv="+typed, nil))
	var tvCookie string
	for _, c := range rec.Result().Cookies() {
		if c.Name == "oauth_tv" {
			tvCookie = c.Value
		}
	}
	if tvCookie != start.Code {
		t.Fatalf("oauth_tv cookie = %q, want %q", tvCookie, start.Code)
	}

	rec = httptest.NewRecorder()
	h.Login(rec, httptest.NewRequest(http.MethodGet, "/auth/login?tv=ZZZZZZZZ", nil))
	if loc := rec.Header().Get("Location"); loc != "/tv?expired" {
		t.Fatalf("unknown code should go back to /tv, got %q", loc)
	}

	if !completeTVLogin(start.Code, "jwt") || completeTVLogin(start.Code, "other") {
		t.Fatal("code should complete exactly once")
	}
	rec = httptest.NewRecorder()
	h.TVPoll(rec, httptest.NewRequest(http.MethodPost, "/auth/tv/poll", strings.NewReader(`{"code":"`+start.Code+`","secret":"`+start.Secret+`"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"jwt"`) {
		t.Fatalf("done poll: %d %s", rec.Code, rec.Body)
	}
	if c := poll(start.Code, start.Secret); c != http.StatusNotFound {
		t.Fatalf("token should be handed out once, got %d", c)
	}
}

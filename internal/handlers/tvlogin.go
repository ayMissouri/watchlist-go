package handlers

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	tvCodeTTL      = 10 * time.Minute
	tvMaxPending   = 10000
	tvCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ23456789" // no vowels and no 0/O/1/I for easy reading
)

type tvLogin struct {
	secret  string
	token   string
	expires time.Time
}

var tvLogins = struct {
	sync.Mutex
	m map[string]*tvLogin
}{m: map[string]*tvLogin{}}

func newTVCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = tvCodeAlphabet[int(b[i])%len(tvCodeAlphabet)]
	}
	return string(b)
}

func normalizeTVCode(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		if strings.ContainsRune(tvCodeAlphabet, r) {
			return r
		}
		return -1
	}, s)
}

func tvPending(code string) bool {
	tvLogins.Lock()
	defer tvLogins.Unlock()
	l := tvLogins.m[code]
	return l != nil && l.token == "" && time.Now().Before(l.expires)
}

func completeTVLogin(code, token string) bool {
	tvLogins.Lock()
	defer tvLogins.Unlock()
	l := tvLogins.m[code]
	if l == nil || l.token != "" || time.Now().After(l.expires) {
		return false
	}
	l.token = token
	return true
}

// TVStart godoc
// @Summary     Start a TV sign-in
// @Description Issues a short code for the TV to show and a secret for it to poll /auth/tv/poll with
// @Tags        auth
// @Produce     json
// @Success     200 {object} map[string]any
// @Failure     503 {object} map[string]string
// @Router      /auth/tv [post]
func (h *AuthHandler) TVStart(w http.ResponseWriter, r *http.Request) {
	s := make([]byte, 32)
	_, _ = rand.Read(s)
	secret := base64.RawURLEncoding.EncodeToString(s)
	now := time.Now()

	tvLogins.Lock()
	for c, l := range tvLogins.m {
		if now.After(l.expires) {
			delete(tvLogins.m, c)
		}
	}
	if len(tvLogins.m) >= tvMaxPending {
		tvLogins.Unlock()
		jsonError(w, "too many pending sign-ins", http.StatusServiceUnavailable)
		return
	}
	code := newTVCode()
	for tvLogins.m[code] != nil {
		code = newTVCode()
	}
	tvLogins.m[code] = &tvLogin{secret: secret, expires: now.Add(tvCodeTTL)}
	tvLogins.Unlock()

	jsonOK(w, map[string]any{
		"code":       code,
		"secret":     secret,
		"expires_in": int(tvCodeTTL.Seconds()),
		"interval":   3,
	})
}

// TVPoll godoc
// @Summary     Poll a TV sign-in
// @Description 202 while waiting for the phone, 200 with the token once (the code is then spent), 404 when unknown or expired
// @Tags        auth
// @Accept      json
// @Produce     json
// @Param       body body object true "{code, secret}"
// @Success     200 {object} map[string]string
// @Success     202 {object} map[string]string
// @Failure     404 {object} map[string]string
// @Router      /auth/tv/poll [post]
func (h *AuthHandler) TVPoll(w http.ResponseWriter, r *http.Request) {
	var req struct{ Code, Secret string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	tvLogins.Lock()
	defer tvLogins.Unlock()
	l := tvLogins.m[req.Code]
	if l == nil || subtle.ConstantTimeCompare([]byte(l.secret), []byte(req.Secret)) != 1 || time.Now().After(l.expires) {
		jsonError(w, "expired", http.StatusNotFound)
		return
	}
	if l.token == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"status":"pending"}`))
		return
	}
	delete(tvLogins.m, req.Code)
	jsonOK(w, map[string]string{"token": l.token})
}

// TVPage godoc
// @Summary     TV sign-in page
// @Description The page a phone opens to enter the code shown on the TV
// @Tags        auth
// @Produce     html
// @Success     200
// @Router      /tv [get]
func (h *AuthHandler) TVPage(w http.ResponseWriter, r *http.Request) {
	msg := ""
	if r.URL.Query().Has("expired") {
		msg = "That code didn't work. Check the code on your TV and try again."
	}
	tvPageHTML(w, http.StatusOK, tvPageData{Form: true, Message: msg})
}

type tvPageData struct {
	Form    bool
	Title   string
	Message string
}

var tvPageTmpl = template.Must(template.New("tv").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Sign in on your TV · awatch</title>
<style>
body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b0b0c;color:#f5f5f5;font:16px/1.5 system-ui,sans-serif;padding:16px;box-sizing:border-box}
main{width:100%;max-width:400px}
h1{font-size:32px;line-height:1.1;letter-spacing:-.04em;margin:0 0 12px}
p{color:#a1a1aa;margin:0 0 24px}
input{width:100%;box-sizing:border-box;height:56px;border-radius:14px;border:1px solid #27272a;background:#141418;color:#f5f5f5;font-size:24px;letter-spacing:.2em;text-align:center;text-transform:uppercase;margin-bottom:12px}
button{width:100%;height:52px;border:0;border-radius:999px;background:#5865f2;color:#fff;font-size:16px;font-weight:600}
</style></head><body><main>
{{if .Form}}<h1>Sign in on your TV</h1>
<p>{{if .Message}}{{.Message}}{{else}}Enter the code shown on your TV, then continue with Discord.{{end}}</p>
<form action="/auth/login" method="get">
<input name="tv" autocomplete="off" autocapitalize="characters" spellcheck="false" placeholder="XXXX-XXXX" required autofocus>
<button>Continue with Discord</button>
</form>{{else}}<h1>{{.Title}}</h1><p>{{.Message}}</p>{{end}}
</main></body></html>`))

func tvPageHTML(w http.ResponseWriter, status int, d tvPageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = tvPageTmpl.Execute(w, d)
}

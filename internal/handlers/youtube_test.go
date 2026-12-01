package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSetYoutubeTokenRejectsBadBodies(t *testing.T) {
	h := &AuthHandler{}
	for _, body := range []string{`"a string"`, `[1]`, `null`, `{`, `{"x":"` + strings.Repeat("a", 5000) + `"}`} {
		rec := httptest.NewRecorder()
		h.SetYoutubeToken(rec, httptest.NewRequest(http.MethodPut, "/auth/youtube", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%.20q: got %d, want 400", body, rec.Code)
		}
	}
}

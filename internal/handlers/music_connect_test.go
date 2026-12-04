package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/ayMissouri/watchlist-go.git/internal/auth"
	"github.com/ayMissouri/watchlist-go.git/internal/middleware"
)

func TestMusicConnect(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-test-secret-test-secret")
	srv := httptest.NewServer(middleware.RequireAuth(http.HandlerFunc((&MusicConnectHandler{}).Connect)))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	write := func(c *websocket.Conn, msg string) {
		t.Helper()
		if err := c.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
			t.Fatal(err)
		}
	}
	dial := func(user, id string) *websocket.Conn {
		t.Helper()
		token, err := auth.IssueJWT(user, user)
		if err != nil {
			t.Fatal(err)
		}
		c, _, err := websocket.Dial(ctx, srv.URL, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}})
		if err != nil {
			t.Fatal(err)
		}
		write(c, `{"id":"`+id+`","name":"`+id+`","kind":"phone"}`)
		return c
	}
	expect := func(c *websocket.Conn, want string) {
		t.Helper()
		_, got, err := c.Read(ctx)
		if err != nil || string(got) != want {
			t.Fatalf("got %s (%v), want %s", got, err, want)
		}
	}
	const aDev, bDev = `{"id":"a","name":"a","kind":"phone"}`, `{"id":"b","name":"b","kind":"phone"}`

	a := dial("1", "a")
	expect(a, `{"devices":[`+aDev+`]}`)
	// Another account sees none of it.
	other := dial("2", "x")
	expect(other, `{"devices":[{"id":"x","name":"x","kind":"phone"}]}`)
	b := dial("1", "b")
	expect(a, `{"devices":[`+aDev+`,`+bDev+`]}`)
	expect(b, `{"devices":[`+aDev+`,`+bDev+`]}`)

	write(b, `{"to":"x","data":0}`)
	write(b, `{"data":1}`)
	write(b, `{"to":"a","data":{"do":"next"}}`)
	expect(a, `{"data":1,"from":"b"}`)
	expect(a, `{"data":{"do":"next"},"from":"b"}`)

	// Reconnecting replaces the old connection, whose end isn't the device leaving.
	b2 := dial("1", "b")
	expect(a, `{"devices":[`+aDev+`,`+bDev+`]}`)
	expect(b2, `{"devices":[`+aDev+`,`+bDev+`]}`)
	if _, _, err := b.Read(ctx); err == nil {
		t.Fatal("the old connection should be closed")
	}
	_ = b2.CloseNow()
	expect(a, `{"devices":[`+aDev+`]}`)

	write(a, `{"to":"x","data":3}`)
	quiet, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	if _, msg, err := other.Read(quiet); err == nil {
		t.Fatalf("a message crossed accounts: %s", msg)
	}
}

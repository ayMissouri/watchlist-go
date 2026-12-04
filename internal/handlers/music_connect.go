package handlers

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/ayMissouri/watchlist-go.git/internal/middleware"
)

const (
	connectMaxMessage = 8 << 20 // a long queue, whole
	connectMaxDevices = 20      // per account
	connectBacklog    = 64      // messages a slow device may fall behind by
	connectPing       = 15 * time.Second
	connectTimeout    = 10 * time.Second
)

type connectDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`

	out  chan []byte
	drop context.CancelFunc
}

// MusicConnectHandler passes messages between one account's devices in music mode, so each can
// control the one playing. It only knows who's connected: the messages are the apps' business.
type MusicConnectHandler struct {
	mu    sync.Mutex
	users map[string]map[string]*connectDevice // by user ID, then device ID
}

// Connect godoc
// @Summary     Connect a device in music mode
// @Description WebSocket. The first message is the device (`id`, `name`, `kind`). The server sends `{"devices": [...]}` whenever one comes or goes, and passes `{"to": "<device id>", "data": ...}` (to every other device without `to`) on as `{"from": "<device id>", "data": ...}`.
// @Tags        music
// @Success     101
// @Failure     401 {object} map[string]string
// @Security    BearerAuth
// @Router      /me/music/connect [get]
func (h *MusicConnectHandler) Connect(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept has answered
	}
	defer func() { _ = c.CloseNow() }()
	c.SetReadLimit(connectMaxMessage)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	d := &connectDevice{out: make(chan []byte, connectBacklog), drop: cancel}
	hello, stop := context.WithTimeout(ctx, connectTimeout)
	_, raw, err := c.Read(hello)
	stop()
	if err != nil {
		return
	}
	if json.Unmarshal(raw, d) != nil || d.ID == "" ||
		tooLong(d.ID, musicMaxNameLen) || tooLong(d.Name, musicMaxNameLen) || tooLong(d.Kind, musicMaxNameLen) {
		_ = c.Close(websocket.StatusPolicyViolation, "the first message is the device: id, name and kind")
		return
	}
	user := middleware.ClaimsFromCtx(r).UserID
	if !h.join(user, d) {
		_ = c.Close(websocket.StatusPolicyViolation, "too many devices")
		return
	}
	defer h.leave(user, d)

	go func() {
		defer cancel()
		for {
			var msg []byte
			select {
			case <-ctx.Done():
				return
			case <-time.After(connectPing):
			case msg = <-d.out:
			}
			step, stop := context.WithTimeout(ctx, connectTimeout)
			var err error
			if msg == nil {
				err = c.Ping(step)
			} else {
				err = c.Write(step, websocket.MessageText, msg)
			}
			stop()
			if err != nil {
				return
			}
		}
	}()

	for {
		_, raw, err := c.Read(ctx)
		if err != nil {
			return
		}
		var m struct {
			To   string          `json:"to"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(raw, &m) != nil || m.Data == nil {
			continue
		}
		h.pass(user, d, m.To, m.Data)
	}
}

// join adds a device; one that reconnects replaces its old connection.
func (h *MusicConnectHandler) join(user string, d *connectDevice) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	devices := h.users[user]
	if devices == nil {
		devices = map[string]*connectDevice{}
	}
	if old := devices[d.ID]; old != nil {
		old.drop()
	} else if len(devices) >= connectMaxDevices {
		return false
	}
	devices[d.ID] = d
	if h.users == nil {
		h.users = map[string]map[string]*connectDevice{}
	}
	h.users[user] = devices
	announce(devices)
	return true
}

func (h *MusicConnectHandler) leave(user string, d *connectDevice) {
	h.mu.Lock()
	defer h.mu.Unlock()

	devices := h.users[user]
	if devices[d.ID] != d {
		return // replaced
	}
	delete(devices, d.ID)
	if len(devices) == 0 {
		delete(h.users, user)
		return
	}
	announce(devices)
}

func (h *MusicConnectHandler) pass(user string, from *connectDevice, to string, data json.RawMessage) {
	msg, err := json.Marshal(map[string]any{"from": from.ID, "data": data})
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	devices := h.users[user]
	if devices[from.ID] != from {
		return // replaced
	}
	for id, d := range devices {
		if d != from && (to == "" || to == id) {
			d.send(msg)
		}
	}
}

func announce(devices map[string]*connectDevice) {
	list := slices.SortedFunc(maps.Values(devices), func(a, b *connectDevice) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	msg, _ := json.Marshal(map[string]any{"devices": list})
	for _, d := range list {
		d.send(msg)
	}
}

// send never waits: a device too far behind is dropped, and catches up by reconnecting.
func (d *connectDevice) send(msg []byte) {
	select {
	case d.out <- msg:
	default:
		d.drop()
	}
}

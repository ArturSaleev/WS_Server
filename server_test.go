package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var a, b, roomID = uuid.NewString(), uuid.NewString(), uuid.NewString()

func waitCount(t *testing.T, h *Hub, n int) {
	t.Helper()
	limit := time.Now().Add(3 * time.Second)
	for {
		h.mu.Lock()
		ok := len(h.clients) == n && (n != 0 || len(h.rooms) == 0)
		h.mu.Unlock()
		if ok {
			return
		}
		if time.Now().After(limit) {
			t.Fatalf("expected %d clients and no orphan rooms on shutdown", n)
		}
		time.Sleep(time.Millisecond)
	}
}

func server(t *testing.T, c Config) (*Hub, string) {
	h := newHub(c)
	s := httptest.NewServer(h.handler())
	t.Cleanup(func() { s.Close(); waitCount(t, h, 0) })
	return h, "ws" + s.URL[4:] + "/ws?user_id="
}

func dial(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetReadDeadline(time.Now().Add(4 * time.Second))
	return c
}

func receive(t *testing.T, c *websocket.Conn, want string) {
	t.Helper()
	var m Message
	if err := c.ReadJSON(&m); err != nil || m.Message != want || m.Type != "app.event" {
		t.Fatalf("%+v %v", m, err)
	}
}

func post(t *testing.T, h *Hub, data string, status int) {
	t.Helper()
	w := httptest.NewRecorder()
	h.handler().ServeHTTP(w, httptest.NewRequest("POST", "/send", strings.NewReader(data)))
	if w.Code != status {
		t.Fatalf("got %d want %d", w.Code, status)
	}
}

func TestRouting(t *testing.T) {
	h, url := server(t, Config{WSAllowClientMessages: true, WSAllowedSenders: []string{a}})
	x := dial(t, url+a+"&room_id="+roomID)
	y := dial(t, url+b)
	z := dial(t, url+uuid.NewString()+"&room_id="+roomID)
	waitCount(t, h, 3)
	m := Message{Type: "app.event", Message: "room", Room: roomID, UserIDs: []string{b}}
	data, _ := json.Marshal(m)
	post(t, h, string(data), 200)
	receive(t, x, "room")
	receive(t, z, "room")
	m.Room = ""
	m.Message = "private"
	if err := x.WriteJSON(m); err != nil {
		t.Fatal(err)
	}
	receive(t, y, "private")
	m.UserIDs = []string{a, b}
	m.Message = "group"
	data, _ = json.Marshal(m)
	post(t, h, string(data), 200)
	receive(t, x, "group")
	receive(t, y, "group")
	for _, raw := range []string{"{", `{"room":"bad","user_ids":["` + a + `"]}`, `{"type":"online_list"}`} {
		if err := x.WriteMessage(websocket.TextMessage, []byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	var result struct {
		Type  string
		Users []string
	}
	if err := x.ReadJSON(&result); err != nil || result.Type != "online_list" || len(result.Users) != 3 {
		t.Fatal(result, err)
	}
}

func TestRestrictions(t *testing.T) {
	for _, cfg := range []Config{{}, {WSAllowClientMessages: true, WSAllowedSenders: []string{b}}} {
		h, url := server(t, cfg)
		c := dial(t, url+a)
		waitCount(t, h, 1)
		if err := c.WriteJSON(Message{Type: "online_list"}); err != nil {
			t.Fatal(err)
		}
		if err := c.WriteJSON(Message{UserIDs: []string{a}}); err != nil {
			t.Fatal(err)
		}
		// A pong proves both preceding frames have been processed.
		c.SetPongHandler(func(string) error {
			h.route(nil, Message{Type: "app.event", Message: "after", UserIDs: []string{a}})
			return nil
		})
		if err := c.WriteMessage(websocket.PingMessage, nil); err != nil {
			t.Fatal(err)
		}
		receive(t, c, "after")
	}
}

func TestReconnect(t *testing.T) {
	h, url := server(t, Config{})
	old := dial(t, url+a+"&room_id="+roomID)
	waitCount(t, h, 1)
	current := dial(t, url+a)
	if _, _, err := old.ReadMessage(); !websocket.IsUnexpectedCloseError(err) {
		t.Fatalf("expected closed connection, got %v", err)
	}
	h.route(nil, Message{Type: "app.event", Message: "new", UserIDs: []string{a}})
	receive(t, current, "new")
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.rooms) != 0 {
		t.Fatal("stale room")
	}
}

func TestSlowAndStale(t *testing.T) {
	for _, m := range []Message{{Room: roomID}, {UserIDs: []string{a}}, {Type: "online_list"}} {
		h := newHub(Config{})
		old := &Client{id: a, room: roomID, done: make(chan struct{}), send: make(chan []byte, 1)}
		h.register(old)
		old.send <- nil
		h.route(old, m)
		select {
		case <-old.done:
		default:
			t.Fatal("slow client retained")
		}
		waitCount(t, h, 0)
		next := &Client{id: a, room: roomID, done: make(chan struct{}), send: make(chan []byte, 1)}
		h.register(next)
		h.disconnect(old)
		h.disconnect(old)
		h.route(old, Message{Room: roomID})
		if len(next.send) != 0 || h.rooms[roomID][a] != next {
			t.Fatal("stale session affected replacement")
		}
		h.disconnect(next)
	}
}

func TestConcurrent(t *testing.T) {
	h, url := server(t, Config{})
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, _, err := websocket.DefaultDialer.Dial(url+uuid.NewString()+"&room_id="+roomID, nil)
			if err != nil {
				t.Error(err)
				return
			}
			h.route(nil, Message{Room: roomID})
			c.Close()
		}()
	}
	wg.Wait()
	waitCount(t, h, 0)
}

func TestValidation(t *testing.T) {
	h, url := server(t, Config{AllowedOrigins: []string{"https://allowed.test"}})
	for _, s := range []string{"{", "{}", `{"room":"bad"}`, `{"user_ids":["1"]}`, `{"room":"` + roomID + `"}{}`} {
		post(t, h, s, 400)
	}
	post(t, h, strings.Repeat(" ", maxMsgSize+1), 413)
	for path, status := range map[string]int{"/ping": 200, "/send": 405} {
		w := httptest.NewRecorder()
		h.handler().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Fatal(w.Code)
		}
	}
	for id, status := range map[string]int{"1": 400, a + "&room_id=bad": 400, a: 403} {
		_, resp, err := websocket.DefaultDialer.Dial(url+id, http.Header{"Origin": {"https://blocked.test"}})
		if err == nil || resp == nil || resp.StatusCode != status {
			t.Fatal(id, resp, err)
		}
	}
	c := dial(t, url+b)
	if err := c.WriteMessage(websocket.TextMessage, make([]byte, maxMsgSize+1)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.ReadMessage(); !websocket.IsCloseError(err, 1009) {
		t.Fatal(err)
	}
}

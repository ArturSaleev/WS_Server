package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type Config struct {
	AllowedOrigins        []string `json:"allowed_origins"`
	ServerMode            string   `json:"server_mode"`
	CertFilePath          string   `json:"cert_file_path"`
	KeyFilePath           string   `json:"key_file_path"`
	Port                  string   `json:"port"`
	WSAllowClientMessages bool     `json:"ws_allow_client_messages"`
	WSAllowedSenders      []string `json:"ws_allowed_senders"`
}

type Message struct {
	Type    string   `json:"type"`
	Message string   `json:"message"`
	Room    string   `json:"room,omitempty"`
	UserIDs []string `json:"user_ids,omitempty"`
}

const (
	pongWait   = 60 * time.Second
	pingPeriod = (pongWait * 9) / 10
	writeWait  = 10 * time.Second
	maxMsgSize = 1024 * 10
)

func (c *Client) readPump() {
	defer c.hub.disconnect(c)
	c.conn.SetReadLimit(maxMsgSize)
	refresh := func(string) error { return c.conn.SetReadDeadline(time.Now().Add(pongWait)) }
	if refresh("") != nil {
		return
	}
	c.conn.SetPongHandler(refresh)
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		if !c.hub.canSend(c.id) {
			continue
		}
		var m Message
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		if m.Type == "online_list" || m.validTarget() {
			c.hub.route(c, m)
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	defer c.conn.Close()
	for {
		var data []byte
		kind := websocket.TextMessage
		select {
		case <-c.done:
			return
		case data = <-c.send:
		case <-ticker.C:
			kind = websocket.PingMessage
		}
		select {
		case <-c.done:
			return
		default:
		}
		if c.conn.SetWriteDeadline(time.Now().Add(writeWait)) != nil || c.conn.WriteMessage(kind, data) != nil {
			return
		}
	}
}

func validID(id string) bool { _, err := uuid.Parse(id); return err == nil }

func (m Message) validTarget() bool {
	if m.Room != "" && !validID(m.Room) {
		return false
	}
	for _, id := range m.UserIDs {
		if !validID(id) {
			return false
		}
	}
	return m.Room != "" || len(m.UserIDs) > 0
}

func (h *Hub) serveWS(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id, room := q.Get("user_id"), q.Get("room_id")
	if !validID(id) || room != "" && !validID(room) {
		http.Error(w, "invalid UUID", 400)
		return
	}
	up := websocket.Upgrader{HandshakeTimeout: writeWait, CheckOrigin: func(r *http.Request) bool {
		origins := r.Header.Values("Origin")
		return len(h.config.AllowedOrigins) == 0 || len(origins) == 0 || len(origins) == 1 && slices.Contains(h.config.AllowedOrigins, origins[0])
	}}
	conn, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &Client{id: id, room: room, conn: conn, send: make(chan []byte, 256), done: make(chan struct{}), hub: h}
	h.register(c)
	go c.writePump()
	c.readPump()
}

func (h *Hub) sendHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", 405)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMsgSize))
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		http.Error(w, "message too large", 413)
		return
	}
	var m Message
	if err != nil || json.Unmarshal(data, &m) != nil || !m.validTarget() {
		http.Error(w, "invalid JSON or target", 400)
		return
	}
	h.route(nil, m)
	io.WriteString(w, "sent")
}

func (h *Hub) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.serveWS)
	mux.HandleFunc("/send", h.sendHTTP)
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	return mux
}

func main() {
	data, err := os.ReadFile("config.json")
	if err != nil {
		log.Fatal(err)
	}
	var config Config
	if err = json.Unmarshal(data, &config); err != nil {
		log.Fatal(err)
	}
	for _, id := range config.WSAllowedSenders {
		if !validID(id) {
			log.Fatal("invalid ws_allowed_senders UUID")
		}
	}
	srv := http.Server{
		Addr: ":" + config.Port, Handler: newHub(config).handler(),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second,
		IdleTimeout: 60 * time.Second,
	}
	if config.ServerMode == "https" {
		log.Fatal(srv.ListenAndServeTLS(config.CertFilePath, config.KeyFilePath))
	}
	if config.ServerMode != "http" && config.ServerMode != "" {
		log.Fatal("invalid server_mode")
	}
	log.Fatal(srv.ListenAndServe())
}

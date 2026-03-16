package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type Config struct {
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

type Client struct {
	id   string
	room string
	conn *websocket.Conn
	send chan []byte
	hub  *Hub
}

type Hub struct {
	clients map[string]*Client
	rooms   map[string]map[string]*Client

	register   chan *Client
	unregister chan *Client
	broadcast  chan Message

	mutex sync.RWMutex

	config Config
}

const (
	pongWait   = 60 * time.Second
	pingPeriod = (pongWait * 9) / 10
	writeWait  = 10 * time.Second
	maxMsgSize = 1024 * 10
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func newHub(config Config) *Hub {
	return &Hub{
		clients:    make(map[string]*Client),
		rooms:      make(map[string]map[string]*Client),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan Message),
		config:     config,
	}
}

func (h *Hub) run() {

	for {

		select {

		case client := <-h.register:

			h.mutex.Lock()

			h.clients[client.id] = client

			if client.room != "" {

				if h.rooms[client.room] == nil {
					h.rooms[client.room] = make(map[string]*Client)
				}

				h.rooms[client.room][client.id] = client
			}

			h.mutex.Unlock()

		case client := <-h.unregister:

			h.mutex.Lock()

			delete(h.clients, client.id)

			if client.room != "" {

				if room, ok := h.rooms[client.room]; ok {

					delete(room, client.id)

					if len(room) == 0 {
						delete(h.rooms, client.room)
					}
				}
			}

			close(client.send)

			h.mutex.Unlock()

		case msg := <-h.broadcast:

			data, err := json.Marshal(msg)
			if err != nil {
				continue
			}

			if msg.Room != "" {

				h.mutex.RLock()
				room, ok := h.rooms[msg.Room]
				h.mutex.RUnlock()

				if !ok {
					continue
				}

				for _, c := range room {

					select {

					case c.send <- data:

					default:

						close(c.send)

						h.mutex.Lock()
						delete(h.clients, c.id)
						delete(room, c.id)
						h.mutex.Unlock()
					}
				}

			} else if len(msg.UserIDs) > 0 {

				h.mutex.RLock()

				for _, id := range msg.UserIDs {

					if c, ok := h.clients[id]; ok {

						select {

						case c.send <- data:

						default:

							close(c.send)

							h.mutex.RUnlock()

							h.mutex.Lock()
							delete(h.clients, c.id)
							h.mutex.Unlock()

							h.mutex.RLock()
						}
					}
				}

				h.mutex.RUnlock()
			}
		}
	}
}

func (h *Hub) canSend(userID string) bool {

	if !h.config.WSAllowClientMessages {
		return false
	}

	if len(h.config.WSAllowedSenders) == 0 {
		return true
	}

	for _, id := range h.config.WSAllowedSenders {

		if id == userID {
			return true
		}
	}

	return false
}

func (c *Client) readPump() {

	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMsgSize)

	c.conn.SetReadDeadline(time.Now().Add(pongWait))

	c.conn.SetPongHandler(func(string) error {

		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {

		_, msg, err := c.conn.ReadMessage()

		if err != nil {
			break
		}

		if !c.hub.canSend(c.id) {
			continue
		}

		var m Message

		if err := json.Unmarshal(msg, &m); err != nil {
			continue
		}

		if m.Room == "" && len(m.UserIDs) == 0 {
			continue
		}

		if m.Type == "online_list" {

			users := c.hub.getOnlineUsers()

			resp := map[string]interface{}{
				"type":  "online_list",
				"users": users,
			}

			data, _ := json.Marshal(resp)

			c.send <- data

			continue
		}

		c.hub.broadcast <- m
	}
}

func (h *Hub) getOnlineUsers() []string {

	h.mutex.RLock()
	defer h.mutex.RUnlock()

	users := make([]string, 0, len(h.clients))

	for id := range h.clients {
		users = append(users, id)
	}

	return users
}

func (c *Client) writePump() {

	ticker := time.NewTicker(pingPeriod)

	defer func() {

		ticker.Stop()
		c.conn.Close()

	}()

	for {

		select {

		case msg, ok := <-c.send:

			c.conn.SetWriteDeadline(time.Now().Add(writeWait))

			if !ok {

				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

		case <-ticker.C:

			c.conn.SetWriteDeadline(time.Now().Add(writeWait))

			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func serveWS(hub *Hub, w http.ResponseWriter, r *http.Request) {

	conn, err := upgrader.Upgrade(w, r, nil)

	if err != nil {
		return
	}

	userID := r.URL.Query().Get("user_id")
	roomID := r.URL.Query().Get("room_id")

	if _, err := uuid.Parse(userID); err != nil {

		conn.Close()
		return
	}

	if roomID != "" {

		if _, err := uuid.Parse(roomID); err != nil {

			conn.Close()
			return
		}
	}

	client := &Client{
		id:   userID,
		room: roomID,
		conn: conn,
		send: make(chan []byte, 256),
		hub:  hub,
	}

	hub.register <- client

	go client.writePump()
	go client.readPump()
}

func sendHTTP(hub *Hub, w http.ResponseWriter, r *http.Request) {

	if r.Method != http.MethodPost {

		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	defer r.Body.Close()

	var msg Message

	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {

		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if msg.Room == "" && len(msg.UserIDs) == 0 {

		http.Error(w, "no target specified", http.StatusBadRequest)
		return
	}

	if msg.Room != "" {

		if _, err := uuid.Parse(msg.Room); err != nil {

			http.Error(w, "invalid room uuid", http.StatusBadRequest)
			return
		}
	}

	for _, id := range msg.UserIDs {

		if _, err := uuid.Parse(id); err != nil {

			http.Error(w, "invalid user uuid", http.StatusBadRequest)
			return
		}
	}

	hub.broadcast <- msg

	w.WriteHeader(http.StatusOK)
	w.Write([]byte("sent"))
}

func pingHandler(w http.ResponseWriter, r *http.Request) {

	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}

func loadConfig() Config {

	var config Config

	file, err := os.Open("config.json")
	if err != nil {

		log.Fatal(err)
	}

	defer file.Close()

	if err := json.NewDecoder(file).Decode(&config); err != nil {

		log.Fatal(err)
	}

	for _, id := range config.WSAllowedSenders {

		if _, err := uuid.Parse(id); err != nil {

			log.Fatalf("invalid ws_allowed_senders uuid: %s", id)
		}
	}

	return config
}

func main() {

	config := loadConfig()

	hub := newHub(config)

	go hub.run()

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {

		serveWS(hub, w, r)
	})

	http.HandleFunc("/send", func(w http.ResponseWriter, r *http.Request) {

		sendHTTP(hub, w, r)
	})

	http.HandleFunc("/ping", pingHandler)

	log.Println("server started :" + config.Port)

	if config.ServerMode == "https" {

		log.Fatal(http.ListenAndServeTLS(
			":"+config.Port,
			config.CertFilePath,
			config.KeyFilePath,
			nil,
		))

	} else {

		log.Fatal(http.ListenAndServe(":"+config.Port, nil))
	}
}

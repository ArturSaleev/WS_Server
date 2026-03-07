package main

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"log"
	"net/http"
	"sync"
	"time"
)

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
	clients    map[string]*Client
	rooms      map[string]map[string]*Client
	register   chan *Client
	unregister chan *Client
	broadcast  chan Message
	mutex      sync.RWMutex
}

const (
	pongWait   = 60 * time.Second
	pingPeriod = (pongWait * 9) / 10
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func newHub() *Hub {
	return &Hub{
		clients:    make(map[string]*Client),
		rooms:      make(map[string]map[string]*Client),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan Message),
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
				delete(h.rooms[client.room], client.id)
			}

			close(client.send)

			h.mutex.Unlock()

		case msg := <-h.broadcast:

			if msg.Room != "" {

				h.mutex.RLock()
				room := h.rooms[msg.Room]
				h.mutex.RUnlock()

				data, _ := json.Marshal(msg)

				for _, c := range room {
					select {
					case c.send <- data:
					default:
						close(c.send)
					}
				}

			} else if len(msg.UserIDs) > 0 {

				data, _ := json.Marshal(msg)

				h.mutex.RLock()

				for _, id := range msg.UserIDs {
					if c, ok := h.clients[id]; ok {
						c.send <- data
					}
				}

				h.mutex.RUnlock()
			}
		}
	}
}

func (c *Client) readPump() {

	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()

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

		var m Message

		if err := json.Unmarshal(msg, &m); err != nil {
			continue
		}

		c.hub.broadcast <- m
	}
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

			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			err := c.conn.WriteMessage(websocket.TextMessage, msg)

			if err != nil {
				return
			}

		case <-ticker.C:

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

	var msg Message

	err := json.NewDecoder(r.Body).Decode(&msg)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// валидация room uuid
	if msg.Room != "" {
		if _, err := uuid.Parse(msg.Room); err != nil {
			http.Error(w, "invalid room uuid", http.StatusBadRequest)
			return
		}
	}

	// валидация user_ids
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

func main() {
	hub := newHub()
	go hub.run()

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		serveWS(hub, w, r)
	})

	http.HandleFunc("/send", func(w http.ResponseWriter, r *http.Request) {
		sendHTTP(hub, w, r)
	})

	http.HandleFunc("/ping", pingHandler)

	log.Println("server started :8080")

	http.ListenAndServe(":8080", nil)
}

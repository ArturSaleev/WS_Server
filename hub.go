package main

import (
	"encoding/json"
	"slices"
	"sync"

	"github.com/gorilla/websocket"
)

type Client struct {
	id, room string
	conn     *websocket.Conn
	send     chan []byte
	done     chan struct{}
	hub      *Hub
}

// mu protects both indexes and all queue operations. Socket I/O runs outside it.
type Hub struct {
	mu      sync.Mutex
	clients map[string]*Client
	rooms   map[string]map[string]*Client
	config  Config
}

func newHub(config Config) *Hub {
	return &Hub{clients: make(map[string]*Client), rooms: make(map[string]map[string]*Client), config: config}
}

func (h *Hub) register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if old := h.clients[c.id]; old != nil {
		h.removeLocked(old)
	}
	h.clients[c.id] = c
	if c.room != "" {
		if h.rooms[c.room] == nil {
			h.rooms[c.room] = make(map[string]*Client)
		}
		h.rooms[c.room][c.id] = c
	}
}

func (h *Hub) disconnect(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removeLocked(c)
}

func (h *Hub) removeLocked(c *Client) {
	// A previous connection may finish after its replacement registered.
	if h.clients[c.id] != c {
		return
	}
	delete(h.clients, c.id)
	if room := h.rooms[c.room]; room != nil {
		delete(room, c.id)
		if len(room) == 0 {
			delete(h.rooms, c.room)
		}
	}
	close(c.done)
}

func (h *Hub) canSend(id string) bool {
	return h.config.WSAllowClientMessages && (len(h.config.WSAllowedSenders) == 0 || slices.Contains(h.config.WSAllowedSenders, id))
}

func (h *Hub) enqueueLocked(c *Client, data []byte) {
	select {
	case c.send <- data:
	default:
		h.removeLocked(c)
	}
}

func (h *Hub) route(sender *Client, m Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if sender != nil {
		if h.clients[sender.id] != sender {
			return
		}
		if m.Type == "online_list" {
			ids := make([]string, 0, len(h.clients))
			for id := range h.clients {
				ids = append(ids, id)
			}
			data, _ := json.Marshal(struct {
				Type  string   `json:"type"`
				Users []string `json:"users"`
			}{"online_list", ids})
			h.enqueueLocked(sender, data)
			return
		}
	}
	data, _ := json.Marshal(m)
	if m.Room != "" {
		for _, c := range h.rooms[m.Room] {
			h.enqueueLocked(c, data)
		}
		return
	}
	for _, id := range m.UserIDs {
		if c := h.clients[id]; c != nil {
			h.enqueueLocked(c, data)
		}
	}
}

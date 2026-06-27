package lumina

import (
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

// upgrader is the default WebSocket upgrader used by Lumina. It accepts
// connections from any origin (configurable by replacing the variable).
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // allow all origins by default
	},
}

// SetWebSocketUpgrader allows replacing the default upgrader with a custom
// one, for example when you need to restrict allowed origins.
func SetWebSocketUpgrader(u websocket.Upgrader) {
	upgrader = u
}

// WebSocketHandler is a function that receives an upgraded WebSocket connection.
type WebSocketHandler func(conn *websocket.Conn)

// WebSocket registers a route that upgrades the HTTP connection to a WebSocket
// and calls the provided handler with the upgraded connection.
func (r *Router) WebSocket(path string, handler WebSocketHandler) {
	r.Get(path, func(c *Context) {
		conn, err := upgrader.Upgrade(c.Response, c.Request, nil)
		if err != nil {
			log.Printf("[Lumina] WebSocket upgrade failed: %v", err)
			return
		}
		handler(conn)
	})
}

// ---------------------------------------------------------------------------
// Hub — broadcast pattern for WebSocket
// ---------------------------------------------------------------------------

// Hub manages a set of WebSocket connections and supports broadcasting
// messages to all connected clients. This is the standard "chat room"
// or "event bus" pattern for WebSocket servers.
type Hub struct {
	clients    map[*websocket.Conn]bool
	broadcast  chan []byte
	register   chan *websocket.Conn
	unregister chan *websocket.Conn
	mu         sync.RWMutex
	done       chan struct{}
}

// NewHub creates and returns a new Hub.
func NewHub() *Hub {
	return &Hub{
		clients:    make(map[*websocket.Conn]bool),
		broadcast:  make(chan []byte, 256),
		register:   make(chan *websocket.Conn),
		unregister: make(chan *websocket.Conn),
		done:       make(chan struct{}),
	}
}

// Run starts the hub's main event loop. It blocks until Stop is called.
// Run should be called as a goroutine.
func (h *Hub) Run() {
	for {
		select {
		case conn := <-h.register:
			h.mu.Lock()
			h.clients[conn] = true
			h.mu.Unlock()
			log.Printf("[Lumina] WebSocket client connected (%d total)", len(h.clients))

		case conn := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[conn]; ok {
				delete(h.clients, conn)
				conn.Close()
				log.Printf("[Lumina] WebSocket client disconnected (%d remaining)", len(h.clients))
			}
			h.mu.Unlock()

		case message := <-h.broadcast:
			h.mu.RLock()
			for conn := range h.clients {
				if err := conn.WriteMessage(websocket.TextMessage, message); err != nil {
					log.Printf("[Lumina] WebSocket write error: %v", err)
					conn.Close()
					h.mu.RUnlock()
					h.mu.Lock()
					delete(h.clients, conn)
					h.mu.Unlock()
					h.mu.RLock()
				}
			}
			h.mu.RUnlock()

		case <-h.done:
			return
		}
	}
}

// Stop signals the hub to shut down its event loop.
func (h *Hub) Stop() {
	close(h.done)
}

// Broadcast sends a message to all connected clients. The data is enqueued
// on the hub's broadcast channel.
func (h *Hub) Broadcast(data []byte) {
	h.broadcast <- data
}

// ClientCount returns the current number of connected clients.
func (h *Hub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// HandleWebSocket registers a WebSocket route that automatically registers
// each connection with the hub and keeps the connection open until the
// client disconnects.
func (r *Router) HandleWebSocket(path string, hub *Hub) {
	r.WebSocket(path, func(conn *websocket.Conn) {
		hub.register <- conn
		defer func() { hub.unregister <- conn }()

		for {
			_, _, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err,
					websocket.CloseGoingAway, websocket.CloseNormalClosure) {
					log.Printf("[Lumina] WebSocket read error: %v", err)
				}
				break
			}
		}
	})
}

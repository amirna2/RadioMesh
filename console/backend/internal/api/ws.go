package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"radiomesh/console/backend/internal/ingest"
)

const (
	// clientBuffer is the number of events a WebSocket client may fall behind by before it
	// is dropped.
	clientBuffer = 256
	writeTimeout = 10 * time.Second
)

// client is one connected WebSocket.
type client struct {
	send chan []byte
	drop context.CancelFunc
}

// Publish sends an event to every connected WebSocket client. It never blocks: a client
// whose buffer is full is dropped, and reconnects and refetches if it is still alive.
func (a *API) Publish(ev ingest.Event) {
	msg, err := json.Marshal(ev)
	if err != nil {
		log.Printf("api: encode event: %v", err)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for c := range a.clients {
		select {
		case c.send <- msg:
		default:
			delete(a.clients, c)
			c.drop()
		}
	}
}

// Close disconnects every WebSocket client.
func (a *API) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for c := range a.clients {
		delete(a.clients, c)
		c.drop()
	}
}

func (a *API) events(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept has already answered the request.
	}
	defer conn.CloseNow()

	// The client sends nothing; reading in the background notices when it goes away.
	ctx, cancel := context.WithCancel(conn.CloseRead(r.Context()))
	defer cancel()

	c := &client{send: make(chan []byte, clientBuffer), drop: cancel}
	a.mu.Lock()
	a.clients[c] = struct{}{}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.clients, c)
		a.mu.Unlock()
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-c.send:
			wctx, wcancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Write(wctx, websocket.MessageText, msg)
			wcancel()
			if err != nil {
				return
			}
		}
	}
}

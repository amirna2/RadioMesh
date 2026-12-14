package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	"radiomesh/console/backend/internal/contract"
	"radiomesh/console/backend/internal/ingest"
	"radiomesh/console/backend/internal/store"
)

var t0 = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

func setup(t *testing.T) (*API, *store.Store, *httptest.Server) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := New(st)
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(func() {
		a.Close()
		srv.Close()
		st.Close()
	})
	return a, st, srv
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

func dial(t *testing.T, a *API, srv *httptest.Server) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	before := a.clientCount()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	// The handshake completes before the server registers the client.
	for deadline := time.Now().Add(5 * time.Second); a.clientCount() == before; {
		if time.Now().After(deadline) {
			t.Fatal("client was not registered")
		}
		time.Sleep(time.Millisecond)
	}
	return conn
}

func (a *API) clientCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.clients)
}

func TestHubsEmpty(t *testing.T) {
	_, _, srv := setup(t)
	status, body := get(t, srv.URL+"/api/v1/hubs")
	if status != 200 || strings.TrimSpace(body) != "[]" {
		t.Errorf("got %d %q, want 200 []", status, body)
	}
}

func TestHubsLists(t *testing.T) {
	_, st, srv := setup(t)
	rssi := -58
	_, err := st.ApplyStatus("A1B2C3D4", contract.Status{
		Online: true, Contract: 1, Name: "HubGateway", Fw: "0.1.0", IP: "192.168.1.42",
		WifiRssi: &rssi, Up: 3512,
	}, t0)
	if err != nil {
		t.Fatal(err)
	}

	status, body := get(t, srv.URL+"/api/v1/hubs")
	if status != 200 {
		t.Fatalf("status = %d", status)
	}
	var hubs []map[string]any
	if err := json.Unmarshal([]byte(body), &hubs); err != nil {
		t.Fatal(err)
	}
	if len(hubs) != 1 {
		t.Fatalf("hubs = %v", hubs)
	}
	want := map[string]any{
		"id": "A1B2C3D4", "name": "HubGateway", "fw": "0.1.0", "ip": "192.168.1.42",
		"inclusion": "", "online": true, "contract": 1.0, "wifiRssi": -58.0, "up": 3512.0,
		"dropped": 0.0, "lastSeen": "2026-12-13T10:00:00Z",
	}
	for k, v := range want {
		if hubs[0][k] != v {
			t.Errorf("%s = %v, want %v", k, hubs[0][k], v)
		}
	}
	if len(hubs[0]) != len(want) {
		t.Errorf("unexpected fields: %v", hubs[0])
	}
}

func TestUnknownAPIPathIs404(t *testing.T) {
	_, _, srv := setup(t)
	if status, _ := get(t, srv.URL+"/api/v1/nothing"); status != 404 {
		t.Errorf("status = %d, want 404", status)
	}
}

func TestEventsDelivered(t *testing.T) {
	a, _, srv := setup(t)
	conn := dial(t, a, srv)

	frame := store.Frame{ID: 7, Hub: "A1B2C3D4", ReceivedAt: t0,
		Rx: contract.Rx{Src: "0000AB01", Dst: "A1B2C3D4", LastHop: "0000AB01", Fc: 240}}
	a.Publish(ingest.Event{Type: "frame", Frame: &frame})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ev struct {
		Type  string         `json:"type"`
		Frame map[string]any `json:"frame"`
	}
	if err := json.Unmarshal(msg, &ev); err != nil {
		t.Fatal(err)
	}
	if ev.Type != "frame" || ev.Frame["src"] != "0000AB01" || ev.Frame["fc"] != 240.0 ||
		ev.Frame["hub"] != "A1B2C3D4" || ev.Frame["id"] != 7.0 ||
		ev.Frame["receivedAt"] != "2026-12-13T10:00:00Z" {
		t.Errorf("unexpected event: %s", msg)
	}
}

// Review Focus 5: a browser that stops reading must not slow ingest or other browsers.
func TestSlowClientDropped(t *testing.T) {
	a, _, srv := setup(t)
	dial(t, a, srv) // never reads
	reader := dial(t, a, srv)
	reader.SetReadLimit(1 << 20)

	// Large events, so the stalled connection's socket buffers fill quickly.
	hub := store.Hub{ID: "A1B2C3D4", Name: strings.Repeat("x", 4096)}
	ev := ingest.Event{Type: "hub", Hub: &hub}

	var received atomic.Int64
	go func() {
		for {
			if _, _, err := reader.Read(context.Background()); err != nil {
				return
			}
			received.Add(1)
		}
	}()

	// Publish in batches smaller than a client's buffer and let the reading client catch
	// up between them, so only the stalled client can fall behind.
	const total, batch = 10000, 100
	var publishing time.Duration
	for sent := 0; sent < total; sent += batch {
		start := time.Now()
		for i := 0; i < batch; i++ {
			a.Publish(ev)
		}
		publishing += time.Since(start)
		for deadline := time.Now().Add(5 * time.Second); received.Load() < int64(sent+batch); {
			if time.Now().After(deadline) {
				t.Fatalf("the reading client received %d of %d events", received.Load(), sent+batch)
			}
			time.Sleep(100 * time.Microsecond)
		}
	}
	if publishing > time.Second {
		t.Errorf("Publish took %v for %d events, want under 1 s", publishing, total)
	}
	if n := a.clientCount(); n > 1 {
		t.Errorf("%d clients still registered, want the stalled one dropped", n)
	}
}

func TestIndexFallback(t *testing.T) {
	a, _, srv := setup(t)
	a.web = fstest.MapFS{
		"index.html":    {Data: []byte("<html>console</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
	for _, p := range []string{"/", "/anything", "/hubs/A1B2C3D4", "/index.html"} {
		status, body := get(t, srv.URL+p)
		if status != 200 || body != "<html>console</html>" {
			t.Errorf("GET %s = %d %q, want the index page", p, status, body)
		}
	}
	if status, body := get(t, srv.URL+"/assets/app.js"); status != 200 || body != "console.log(1)" {
		t.Errorf("GET /assets/app.js = %d %q", status, body)
	}
}

func TestWebNotBuilt(t *testing.T) {
	a, _, srv := setup(t)
	a.web = fstest.MapFS{}
	status, body := get(t, srv.URL+"/")
	if status != 404 || !strings.Contains(body, "make -C console build") {
		t.Errorf("GET / = %d %q, want a 404 that says how to build", status, body)
	}
}

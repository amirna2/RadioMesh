package ingest

import (
	"sync"
	"testing"
	"time"

	"radiomesh/console/backend/internal/store"
)

const (
	hubID       = "A1B2C3D4"
	statusTopic = "radiomesh/v1/A1B2C3D4/status"
	rxTopic     = "radiomesh/v1/A1B2C3D4/rx"
	statusJSON  = `{"online":true,"contract":1,"name":"HubGateway","fw":"0.1.0","ip":"192.168.1.42","wifiRssi":-58,"up":3512,"inclusion":"","dropped":0}`
	rxJSON      = `{"src":"0000AB01","dst":"A1B2C3D4","topic":16,"devType":2,"hops":0,"lastHop":"0000AB01","fc":240,"rssi":-71,"snr":9.5,"len":14,"data":"000000F00E744B3003F53A1F2D05"}`
)

var clock = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

type fixture struct {
	in     *Ingest
	st     *store.Store
	events []Event
}

func setup(t *testing.T) *fixture {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := &fixture{st: st}
	f.in = New(st, func(ev Event) { f.events = append(f.events, ev) }, func() time.Time { return clock })
	return f
}

func (f *fixture) frameCount(t *testing.T) int64 {
	t.Helper()
	n, err := f.st.FrameCount(hubID)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStatusEmitsHubEvent(t *testing.T) {
	f := setup(t)
	f.in.Handle(statusTopic, []byte(statusJSON))

	if len(f.events) != 1 || f.events[0].Type != "hub" || f.events[0].Hub == nil {
		t.Fatalf("events = %+v, want one hub event", f.events)
	}
	h := f.events[0].Hub
	if h.ID != hubID || !h.Online || h.Name != "HubGateway" || !h.LastSeen.Equal(clock) {
		t.Errorf("unexpected hub in event: %+v", h)
	}
}

func TestLastWillEmitsOfflineHub(t *testing.T) {
	f := setup(t)
	f.in.Handle(statusTopic, []byte(statusJSON))
	f.in.Handle(statusTopic, []byte(`{"online":false}`))

	if len(f.events) != 2 || f.events[1].Hub == nil {
		t.Fatalf("events = %+v, want two hub events", f.events)
	}
	if h := f.events[1].Hub; h.Online || h.Name != "HubGateway" {
		t.Errorf("unexpected hub after last-will: %+v", h)
	}
}

func TestRxEmitsFrameEvent(t *testing.T) {
	f := setup(t)
	f.in.Handle(statusTopic, []byte(statusJSON))
	f.in.Handle(rxTopic, []byte(rxJSON))

	if len(f.events) != 2 || f.events[1].Type != "frame" || f.events[1].Frame == nil {
		t.Fatalf("events = %+v, want a hub event then a frame event", f.events)
	}
	fr := f.events[1].Frame
	if fr.Hub != hubID || fr.Src != "0000AB01" || fr.Fc != 240 || !fr.ReceivedAt.Equal(clock) {
		t.Errorf("unexpected frame in event: %+v", fr)
	}
}

// Review Focus 3.
func TestRxBeforeStatus(t *testing.T) {
	f := setup(t)
	f.in.Handle(rxTopic, []byte(rxJSON))

	if len(f.events) != 2 || f.events[0].Type != "hub" || f.events[1].Type != "frame" {
		t.Fatalf("events = %+v, want a hub event then a frame event", f.events)
	}
	if h := f.events[0].Hub; h.ID != hubID || h.Online || h.Name != "" {
		t.Errorf("unexpected hub: %+v", h)
	}
	if n := f.frameCount(t); n != 1 {
		t.Errorf("FrameCount = %d, want 1", n)
	}

	// A second frame from the now-known hub does not announce the hub again.
	f.in.Handle(rxTopic, []byte(rxJSON))
	if len(f.events) != 3 || f.events[2].Type != "frame" {
		t.Errorf("events after second frame = %+v", f.events)
	}
}

// Review Focus 1.
func TestMalformedIgnored(t *testing.T) {
	f := setup(t)
	f.in.Handle(rxTopic, []byte("not json"))
	f.in.Handle(rxTopic, []byte(`{"src":"0000AB01"}`))
	f.in.Handle(statusTopic, []byte(`{"online":true}`))
	f.in.Handle(statusTopic, nil)

	if len(f.events) != 0 {
		t.Errorf("events = %+v, want none", f.events)
	}
	if n := f.frameCount(t); n != 0 {
		t.Errorf("FrameCount = %d, want 0", n)
	}
	if hubs, _ := f.st.Hubs(); len(hubs) != 0 {
		t.Errorf("hubs = %+v, want none", hubs)
	}
	if got := f.in.Rejected(); got != 4 {
		t.Errorf("Rejected() = %d, want 4", got)
	}

	// The backend keeps serving.
	f.in.Handle(rxTopic, []byte(rxJSON))
	if n := f.frameCount(t); n != 1 {
		t.Errorf("FrameCount after a valid frame = %d, want 1", n)
	}
}

// Review Focus 2.
func TestForeignTopicIgnored(t *testing.T) {
	f := setup(t)
	for _, topic := range []string{
		"radiomesh/v2/A1B2C3D4/rx", "foo/bar", "radiomesh/v1/a1b2c3d4/rx",
		"radiomesh/v1/A1B2C3D4/cmd", "radiomesh/v1/A1B2C3D4/inclusion",
	} {
		f.in.Handle(topic, []byte(rxJSON))
	}
	if len(f.events) != 0 {
		t.Errorf("events = %+v, want none", f.events)
	}
	if got := f.in.Rejected(); got != 0 {
		t.Errorf("Rejected() = %d, want 0", got)
	}
	if hubs, _ := f.st.Hubs(); len(hubs) != 0 {
		t.Errorf("hubs = %+v, want none", hubs)
	}
}

func TestConcurrentHandle(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var mu sync.Mutex
	hubEvents, frameEvents := 0, 0
	in := New(st, func(ev Event) {
		mu.Lock()
		defer mu.Unlock()
		if ev.Type == "hub" {
			hubEvents++
		} else {
			frameEvents++
		}
	}, time.Now)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				in.Handle(rxTopic, []byte(rxJSON))
			}
		}()
	}
	wg.Wait()

	if hubEvents != 1 || frameEvents != 200 {
		t.Errorf("hub events = %d, frame events = %d, want 1 and 200", hubEvents, frameEvents)
	}
}

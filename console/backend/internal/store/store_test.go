package store

import (
	"testing"
	"time"

	"radiomesh/console/backend/internal/contract"
)

var t0 = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

func fullStatus() contract.Status {
	rssi := -58
	return contract.Status{
		Online: true, Contract: 1, Name: "HubGateway", Fw: "0.1.0", IP: "192.168.1.42",
		WifiRssi: &rssi, Up: 3512, Inclusion: "", Dropped: 0,
	}
}

func sampleRx() contract.Rx {
	return contract.Rx{
		Src: "0000AB01", Dst: "A1B2C3D4", Topic: 16, DevType: 2, Hops: 0, LastHop: "0000AB01",
		Fc: 240, Rssi: -71, Snr: 9.5, Len: 14, Data: "000000F00E744B3003F53A1F2D05",
	}
}

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestHubsEmptyIsNotNil(t *testing.T) {
	s := open(t, t.TempDir())
	hubs, err := s.Hubs()
	if err != nil {
		t.Fatal(err)
	}
	if hubs == nil || len(hubs) != 0 {
		t.Errorf("Hubs() = %#v, want an empty non-nil slice", hubs)
	}
}

func TestApplyStatusCreatesAndUpdates(t *testing.T) {
	s := open(t, t.TempDir())
	h, err := s.ApplyStatus("A1B2C3D4", fullStatus(), t0)
	if err != nil {
		t.Fatal(err)
	}
	if !h.Online || h.Name != "HubGateway" || h.IP != "192.168.1.42" || h.Contract != 1 ||
		h.WifiRssi == nil || *h.WifiRssi != -58 || h.Up != 3512 || !h.LastSeen.Equal(t0) {
		t.Errorf("unexpected hub after first status: %+v", h)
	}

	st := fullStatus()
	st.IP = "192.168.1.43"
	st.WifiRssi = nil
	h, err = s.ApplyStatus("A1B2C3D4", st, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if h.IP != "192.168.1.43" || h.WifiRssi != nil || !h.LastSeen.Equal(t0.Add(time.Minute)) {
		t.Errorf("unexpected hub after second status: %+v", h)
	}

	hubs, err := s.Hubs()
	if err != nil {
		t.Fatal(err)
	}
	if len(hubs) != 1 {
		t.Errorf("len(Hubs()) = %d, want 1", len(hubs))
	}
}

func TestHubsOrderedByID(t *testing.T) {
	s := open(t, t.TempDir())
	for _, id := range []string{"B0000000", "A0000000", "C0000000"} {
		if _, err := s.ApplyStatus(id, fullStatus(), t0); err != nil {
			t.Fatal(err)
		}
	}
	hubs, err := s.Hubs()
	if err != nil {
		t.Fatal(err)
	}
	if len(hubs) != 3 || hubs[0].ID != "A0000000" || hubs[1].ID != "B0000000" || hubs[2].ID != "C0000000" {
		t.Errorf("unexpected order: %+v", hubs)
	}
}

func TestLastWillKeepsFields(t *testing.T) {
	s := open(t, t.TempDir())
	if _, err := s.ApplyStatus("A1B2C3D4", fullStatus(), t0); err != nil {
		t.Fatal(err)
	}
	h, err := s.ApplyStatus("A1B2C3D4", contract.Status{Online: false}, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if h.Online {
		t.Error("hub is still online after the last-will")
	}
	if h.Name != "HubGateway" || h.Fw != "0.1.0" || h.IP != "192.168.1.42" {
		t.Errorf("fields lost after the last-will: %+v", h)
	}
	if !h.LastSeen.Equal(t0) {
		t.Errorf("LastSeen = %v, want the time of the last message from the hub itself, %v", h.LastSeen, t0)
	}
}

func TestEnsureHub(t *testing.T) {
	s := open(t, t.TempDir())
	h, err := s.EnsureHub("A1B2C3D4", t0)
	if err != nil {
		t.Fatal(err)
	}
	if h.ID != "A1B2C3D4" || h.Online || h.Name != "" || h.IP != "" {
		t.Errorf("unexpected new hub: %+v", h)
	}

	if _, err := s.ApplyStatus("A1B2C3D4", fullStatus(), t0); err != nil {
		t.Fatal(err)
	}
	h, err = s.EnsureHub("A1B2C3D4", t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !h.Online || h.Name != "HubGateway" || !h.LastSeen.Equal(t0) {
		t.Errorf("EnsureHub changed a known hub: %+v", h)
	}
}

func TestHasHub(t *testing.T) {
	s := open(t, t.TempDir())
	if known, err := s.HasHub("A1B2C3D4"); err != nil || known {
		t.Errorf("HasHub before = (%v, %v), want (false, nil)", known, err)
	}
	if _, err := s.EnsureHub("A1B2C3D4", t0); err != nil {
		t.Fatal(err)
	}
	if known, err := s.HasHub("A1B2C3D4"); err != nil || !known {
		t.Errorf("HasHub after = (%v, %v), want (true, nil)", known, err)
	}
}

func TestAddFrame(t *testing.T) {
	s := open(t, t.TempDir())
	f, err := s.AddFrame("A1B2C3D4", sampleRx(), t0)
	if err != nil {
		t.Fatal(err)
	}
	if f.ID == 0 || f.Hub != "A1B2C3D4" || f.Rx != sampleRx() || !f.ReceivedAt.Equal(t0) {
		t.Errorf("unexpected frame: %+v", f)
	}
	n, err := s.FrameCount("A1B2C3D4")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("FrameCount = %d, want 1", n)
	}
	if n, _ := s.FrameCount("FFFFFFFF"); n != 0 {
		t.Errorf("FrameCount for another hub = %d, want 0", n)
	}
}

// Review Focus 4: the broker's retained messages do not survive a restart, so a stored hub
// must be listed and offline until it reconnects.
func TestReopenMarksOffline(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	st := fullStatus()
	st.Inclusion = "0000AB01"
	if _, err := s.ApplyStatus("A1B2C3D4", st, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddFrame("A1B2C3D4", sampleRx(), t0); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s = open(t, dir)
	hubs, err := s.Hubs()
	if err != nil {
		t.Fatal(err)
	}
	if len(hubs) != 1 || hubs[0].Online || hubs[0].Name != "HubGateway" || hubs[0].Inclusion != "" {
		t.Errorf("after reopen: %+v", hubs)
	}
	if n, _ := s.FrameCount("A1B2C3D4"); n != 1 {
		t.Errorf("FrameCount after reopen = %d, want 1", n)
	}
}

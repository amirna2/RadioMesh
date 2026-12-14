package contract

import (
	"encoding/json"
	"testing"
)

// The examples of hub contract sections 4 and 5.
const statusExample = `{"online":true,"contract":1,"name":"HubGateway","fw":"0.1.0","ip":"192.168.1.42",
 "wifiRssi":-58,"up":3512,"inclusion":"","dropped":0}`

const rxExample = `{"src":"0000AB01","dst":"A1B2C3D4","topic":16,"devType":2,"hops":0,"lastHop":"0000AB01",
 "fc":240,"rssi":-71,"snr":9.5,"len":14,"data":"000000F00E744B3003F53A1F2D05"}`

// without returns the JSON object with one key removed.
func without(t *testing.T, doc, key string) []byte {
	t.Helper()
	return with(t, doc, key, nil)
}

// with returns the JSON object with one key set (or removed when value is nil).
func with(t *testing.T, doc, key string, value any) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(doc), &m); err != nil {
		t.Fatal(err)
	}
	if value == nil {
		delete(m, key)
	} else {
		m[key] = value
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestParseTopic(t *testing.T) {
	cases := []struct {
		topic string
		hub   string
		kind  Kind
		ok    bool
	}{
		{"radiomesh/v1/A1B2C3D4/status", "A1B2C3D4", KindStatus, true},
		{"radiomesh/v1/A1B2C3D4/rx", "A1B2C3D4", KindRx, true},
		{"radiomesh/v2/A1B2C3D4/rx", "", 0, false},
		{"radiomesh/v1/a1b2c3d4/rx", "", 0, false},
		{"radiomesh/v1/A1B2/rx", "", 0, false},
		{"radiomesh/v1/A1B2C3D4/cmd", "", 0, false},
		{"other/v1/A1B2C3D4/rx", "", 0, false},
		{"radiomesh/v1/A1B2C3D4/rx/extra", "", 0, false},
		{"radiomesh/v1/A1B2C3DG/rx", "", 0, false},
		{"", "", 0, false},
	}
	for _, c := range cases {
		hub, kind, ok := ParseTopic(c.topic)
		if ok != c.ok || hub != c.hub || (ok && kind != c.kind) {
			t.Errorf("ParseTopic(%q) = (%q, %v, %v), want (%q, %v, %v)",
				c.topic, hub, kind, ok, c.hub, c.kind, c.ok)
		}
	}
}

func TestParseStatusExample(t *testing.T) {
	st, err := ParseStatus([]byte(statusExample))
	if err != nil {
		t.Fatal(err)
	}
	if !st.Online || st.Contract != 1 || st.Name != "HubGateway" || st.Fw != "0.1.0" ||
		st.IP != "192.168.1.42" || st.Up != 3512 || st.Inclusion != "" || st.Dropped != 0 {
		t.Errorf("unexpected status: %+v", st)
	}
	if st.WifiRssi == nil || *st.WifiRssi != -58 {
		t.Errorf("wifiRssi = %v, want -58", st.WifiRssi)
	}
}

func TestParseStatusWithoutWifiRssi(t *testing.T) {
	st, err := ParseStatus(without(t, statusExample, "wifiRssi"))
	if err != nil {
		t.Fatal(err)
	}
	if st.WifiRssi != nil {
		t.Errorf("wifiRssi = %v, want nil", *st.WifiRssi)
	}
}

func TestParseStatusLastWill(t *testing.T) {
	st, err := ParseStatus([]byte(`{"online":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if st.Online {
		t.Error("Online = true, want false")
	}
}

func TestParseStatusRejects(t *testing.T) {
	cases := map[string][]byte{
		"not json":          []byte("not json"),
		"not an object":     []byte(`[1,2]`),
		"trailing data":     []byte(`{"online":false} x`),
		"online missing":    without(t, statusExample, "online"),
		"online wrong type": with(t, statusExample, "online", "yes"),
		"name wrong type":   with(t, statusExample, "name", 7),
	}
	for _, key := range []string{"contract", "name", "fw", "ip", "up", "inclusion", "dropped"} {
		cases[key+" missing"] = without(t, statusExample, key)
	}
	for name, payload := range cases {
		if _, err := ParseStatus(payload); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestParseRxExample(t *testing.T) {
	rx, err := ParseRx([]byte(rxExample))
	if err != nil {
		t.Fatal(err)
	}
	want := Rx{
		Src: "0000AB01", Dst: "A1B2C3D4", Topic: 16, DevType: 2, Hops: 0, LastHop: "0000AB01",
		Fc: 240, Rssi: -71, Snr: 9.5, Len: 14, Data: "000000F00E744B3003F53A1F2D05",
	}
	if rx != want {
		t.Errorf("got %+v, want %+v", rx, want)
	}
}

func TestParseRxEmptyPayload(t *testing.T) {
	payload := with(t, string(with(t, rxExample, "data", "")), "len", 0)
	// "len":0 is removed by with() only for nil; 0 is kept.
	rx, err := ParseRx(payload)
	if err != nil {
		t.Fatal(err)
	}
	if rx.Len != 0 || rx.Data != "" {
		t.Errorf("got %+v", rx)
	}
}

func TestParseRxRejects(t *testing.T) {
	cases := map[string][]byte{
		"not json":           []byte("not json"),
		"src lowercase":      with(t, rxExample, "src", "0000ab01"),
		"src short":          with(t, rxExample, "src", "AB01"),
		"dst not hex":        with(t, rxExample, "dst", "A1B2C3DG"),
		"lastHop short":      with(t, rxExample, "lastHop", "01"),
		"data odd length":    with(t, rxExample, "data", "000000F00E744B3003F53A1F2D0"),
		"data not hex":       with(t, rxExample, "data", "000000F00E744B3003F53A1F2DZZ"),
		"data lowercase":     with(t, rxExample, "data", "000000f00e744b3003f53a1f2d05"),
		"len mismatch":       with(t, rxExample, "len", 13),
		"topic too large":    with(t, rxExample, "topic", 256),
		"topic negative":     with(t, rxExample, "topic", -1),
		"fc negative":        with(t, rxExample, "fc", -1),
		"topic not a number": with(t, rxExample, "topic", "16"),
	}
	for _, key := range []string{
		"src", "dst", "topic", "devType", "hops", "lastHop", "fc", "rssi", "snr", "len", "data",
	} {
		cases[key+" missing"] = without(t, rxExample, key)
	}
	for name, payload := range cases {
		if _, err := ParseRx(payload); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestUnknownFieldsIgnored(t *testing.T) {
	if _, err := ParseStatus(with(t, statusExample, "future", 1)); err != nil {
		t.Errorf("status: %v", err)
	}
	if _, err := ParseRx(with(t, rxExample, "future", 1)); err != nil {
		t.Errorf("rx: %v", err)
	}
}

func TestRxJSONNames(t *testing.T) {
	rx, err := ParseRx([]byte(rxExample))
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(rx)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseRx(out)
	if err != nil {
		t.Fatalf("marshalled rx does not parse: %v (%s)", err, out)
	}
	if back != rx {
		t.Errorf("round trip changed the value: %+v != %+v", back, rx)
	}
}

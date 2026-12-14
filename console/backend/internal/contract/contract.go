// Package contract holds the Go types, parsing and validation for hub contract messages
// (docs/companion-app/02-hub-contract.md, contract version 1). It is the only package that
// knows the JSON a hub publishes.
package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Prefix is the topic prefix of contract version 1.
const Prefix = "radiomesh/v1/"

// Kind is the kind of message a hub topic carries.
type Kind int

const (
	KindStatus Kind = iota
	KindRx
)

// Status is the payload of radiomesh/v1/<hub>/status (contract section 4).
type Status struct {
	Online    bool   `json:"online"`
	Contract  int    `json:"contract"`
	Name      string `json:"name"`
	Fw        string `json:"fw"`
	IP        string `json:"ip"`
	WifiRssi  *int   `json:"wifiRssi,omitempty"`
	Up        int64  `json:"up"`
	Inclusion string `json:"inclusion"`
	Dropped   int64  `json:"dropped"`
}

// Rx is the payload of radiomesh/v1/<hub>/rx (contract section 5).
type Rx struct {
	Src     string  `json:"src"`
	Dst     string  `json:"dst"`
	Topic   int     `json:"topic"`
	DevType int     `json:"devType"`
	Hops    int     `json:"hops"`
	LastHop string  `json:"lastHop"`
	Fc      uint32  `json:"fc"`
	Rssi    int     `json:"rssi"`
	Snr     float64 `json:"snr"`
	Len     int     `json:"len"`
	Data    string  `json:"data"`
}

// ParseTopic accepts only "radiomesh/v1/<HUB>/status" and "radiomesh/v1/<HUB>/rx".
// ok is false for anything else, including a hub that is not 8 uppercase hex digits.
func ParseTopic(topic string) (hub string, kind Kind, ok bool) {
	rest, found := strings.CutPrefix(topic, Prefix)
	if !found {
		return "", 0, false
	}
	hub, leaf, found := strings.Cut(rest, "/")
	if !found || !IsDeviceID(hub) {
		return "", 0, false
	}
	switch leaf {
	case "status":
		return hub, KindStatus, true
	case "rx":
		return hub, KindRx, true
	}
	return "", 0, false
}

// IsDeviceID reports whether s is a 4-byte device ID as 8 uppercase hex digits.
func IsDeviceID(s string) bool {
	return len(s) == 8 && isUpperHex(s)
}

func isUpperHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// ParseStatus parses a status payload. The last-will carries only "online": false; a
// status with "online": true must carry every required field.
func ParseStatus(payload []byte) (Status, error) {
	fields, err := object(payload)
	if err != nil {
		return Status{}, err
	}
	var st Status
	if err := need(fields, "online", &st.Online); err != nil {
		return Status{}, err
	}
	if !st.Online {
		return st, nil
	}
	for _, f := range []struct {
		name string
		dst  any
	}{
		{"contract", &st.Contract}, {"name", &st.Name}, {"fw", &st.Fw}, {"ip", &st.IP},
		{"up", &st.Up}, {"inclusion", &st.Inclusion}, {"dropped", &st.Dropped},
	} {
		if err := need(fields, f.name, f.dst); err != nil {
			return Status{}, err
		}
	}
	if raw, present := fields["wifiRssi"]; present {
		if err := json.Unmarshal(raw, &st.WifiRssi); err != nil {
			return Status{}, fmt.Errorf("wifiRssi: %w", err)
		}
	}
	return st, nil
}

// ParseRx parses and validates an rx payload.
func ParseRx(payload []byte) (Rx, error) {
	fields, err := object(payload)
	if err != nil {
		return Rx{}, err
	}
	var rx Rx
	for _, f := range []struct {
		name string
		dst  any
	}{
		{"src", &rx.Src}, {"dst", &rx.Dst}, {"topic", &rx.Topic}, {"devType", &rx.DevType},
		{"hops", &rx.Hops}, {"lastHop", &rx.LastHop}, {"fc", &rx.Fc}, {"rssi", &rx.Rssi},
		{"snr", &rx.Snr}, {"len", &rx.Len}, {"data", &rx.Data},
	} {
		if err := need(fields, f.name, f.dst); err != nil {
			return Rx{}, err
		}
	}
	for _, id := range []struct{ name, value string }{
		{"src", rx.Src}, {"dst", rx.Dst}, {"lastHop", rx.LastHop},
	} {
		if !IsDeviceID(id.value) {
			return Rx{}, fmt.Errorf("%s: %q is not 8 uppercase hex digits", id.name, id.value)
		}
	}
	for _, b := range []struct {
		name  string
		value int
	}{{"topic", rx.Topic}, {"devType", rx.DevType}, {"hops", rx.Hops}} {
		if b.value < 0 || b.value > 255 {
			return Rx{}, fmt.Errorf("%s: %d is outside 0-255", b.name, b.value)
		}
	}
	if len(rx.Data)%2 != 0 || !isUpperHex(rx.Data) {
		return Rx{}, fmt.Errorf("data: not an uppercase hex byte string")
	}
	if rx.Len != len(rx.Data)/2 {
		return Rx{}, fmt.Errorf("len: %d does not match %d bytes of data", rx.Len, len(rx.Data)/2)
	}
	return rx, nil
}

// object decodes a payload that must be exactly one JSON object.
func object(payload []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(payload))
	var fields map[string]json.RawMessage
	if err := dec.Decode(&fields); err != nil {
		return nil, fmt.Errorf("payload is not a JSON object: %w", err)
	}
	if fields == nil {
		return nil, fmt.Errorf("payload is not a JSON object")
	}
	if dec.More() {
		return nil, fmt.Errorf("payload has trailing data")
	}
	return fields, nil
}

// need decodes a required field into dst. A missing or null field is an error, so a Go
// zero value never passes as present.
func need(fields map[string]json.RawMessage, name string, dst any) error {
	raw, present := fields[name]
	if !present || string(raw) == "null" {
		return fmt.Errorf("%s: required field is missing", name)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Package ingest turns hub contract messages into store updates and live events.
package ingest

import (
	"log"
	"sync"
	"time"

	"radiomesh/console/backend/internal/contract"
	"radiomesh/console/backend/internal/store"
)

// Event is one live event. It carries the full new object, so a receiver replaces what it
// has and never computes state itself.
type Event struct {
	Type  string       `json:"type"` // "hub" or "frame"
	Hub   *store.Hub   `json:"hub,omitempty"`
	Frame *store.Frame `json:"frame,omitempty"`
}

// Sink receives live events. It must not block.
type Sink func(Event)

// Ingest applies hub messages to the store and emits live events.
type Ingest struct {
	mu       sync.Mutex
	st       *store.Store
	sink     Sink
	now      func() time.Time
	rejected int64
}

// New returns an Ingest that writes to st, emits to sink and reads the time from now.
func New(st *store.Store, sink Sink, now func() time.Time) *Ingest {
	return &Ingest{st: st, sink: sink, now: now}
}

// Handle processes one published message. It is safe to call from several goroutines.
// Messages on topics that are not hub contract topics are ignored; messages on contract
// topics that do not parse are refused and counted.
func (in *Ingest) Handle(topic string, payload []byte) {
	hub, kind, ok := contract.ParseTopic(topic)
	if !ok {
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()

	var err error
	switch kind {
	case contract.KindStatus:
		err = in.status(hub, payload)
	case contract.KindRx:
		err = in.rx(hub, payload)
	}
	if err != nil {
		in.rejected++
		log.Printf("ingest: refused message on %s: %v", topic, err)
	}
}

// Rejected returns the number of messages on contract topics that were refused.
func (in *Ingest) Rejected() int64 {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.rejected
}

func (in *Ingest) status(hub string, payload []byte) error {
	st, err := contract.ParseStatus(payload)
	if err != nil {
		return err
	}
	h, err := in.st.ApplyStatus(hub, st, in.now())
	if err != nil {
		return err
	}
	in.sink(Event{Type: "hub", Hub: &h})
	return nil
}

func (in *Ingest) rx(hub string, payload []byte) error {
	rx, err := contract.ParseRx(payload)
	if err != nil {
		return err
	}
	now := in.now()
	known, err := in.st.HasHub(hub)
	if err != nil {
		return err
	}
	if !known {
		// A frame can arrive before the hub's status, for example after a console restart.
		h, err := in.st.EnsureHub(hub, now)
		if err != nil {
			return err
		}
		in.sink(Event{Type: "hub", Hub: &h})
	}
	f, err := in.st.AddFrame(hub, rx, now)
	if err != nil {
		return err
	}
	in.sink(Event{Type: "frame", Frame: &f})
	return nil
}

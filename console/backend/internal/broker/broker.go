// Package broker runs the MQTT broker embedded in the console and hands every published
// message to a callback.
package broker

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"

	mqtt "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"
)

// Broker is a running embedded MQTT broker.
type Broker struct {
	server   *mqtt.Server
	listener *listeners.TCP
}

// Start listens on addr and serves MQTT. onPublish is called for every message a client
// publishes and for every last-will the broker sends. It is called from broker goroutines
// and must not block.
func Start(addr string, onPublish func(topic string, payload []byte)) (*Broker, error) {
	server := mqtt.New(&mqtt.Options{
		Logger: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
	})
	// The console runs on a trusted network (requirements, security position S1).
	if err := server.AddHook(new(auth.AllowHook), nil); err != nil {
		return nil, fmt.Errorf("broker: %w", err)
	}
	if err := server.AddHook(&publishHook{onPublish: onPublish}, nil); err != nil {
		return nil, fmt.Errorf("broker: %w", err)
	}
	listener := listeners.NewTCP(listeners.Config{ID: "mqtt", Address: addr})
	if err := server.AddListener(listener); err != nil {
		return nil, fmt.Errorf("broker: listen on %s: %w", addr, err)
	}
	if err := server.Serve(); err != nil {
		return nil, fmt.Errorf("broker: %w", err)
	}
	return &Broker{server: server, listener: listener}, nil
}

// Addr returns the address the broker is listening on.
func (b *Broker) Addr() string {
	return b.listener.Address()
}

// Close stops the broker and disconnects its clients.
func (b *Broker) Close() error {
	return b.server.Close()
}

type publishHook struct {
	mqtt.HookBase
	onPublish func(topic string, payload []byte)
}

func (h *publishHook) ID() string {
	return "rmconsole-publish"
}

func (h *publishHook) Provides(b byte) bool {
	return bytes.Contains([]byte{mqtt.OnPublished, mqtt.OnWillSent}, []byte{b})
}

func (h *publishHook) OnPublished(_ *mqtt.Client, pk packets.Packet) {
	h.onPublish(pk.TopicName, pk.Payload)
}

func (h *publishHook) OnWillSent(_ *mqtt.Client, pk packets.Packet) {
	h.onPublish(pk.TopicName, pk.Payload)
}

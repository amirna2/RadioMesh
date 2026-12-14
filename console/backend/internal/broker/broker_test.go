package broker

import (
	"net"
	"net/url"
	"testing"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

type message struct {
	topic   string
	payload string
}

func startBroker(t *testing.T) (*Broker, chan message) {
	t.Helper()
	got := make(chan message, 16)
	b, err := Start("127.0.0.1:0", func(topic string, payload []byte) {
		got <- message{topic, string(payload)}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	return b, got
}

func connect(t *testing.T, opts *paho.ClientOptions) paho.Client {
	t.Helper()
	c := paho.NewClient(opts)
	if tok := c.Connect(); !tok.WaitTimeout(5*time.Second) || tok.Error() != nil {
		t.Fatalf("connect: %v", tok.Error())
	}
	return c
}

func expect(t *testing.T, got chan message, want message, within time.Duration) {
	t.Helper()
	select {
	case m := <-got:
		if m != want {
			t.Errorf("got %+v, want %+v", m, want)
		}
	case <-time.After(within):
		t.Fatalf("no message within %v, want %+v", within, want)
	}
}

func TestPublishReachesHook(t *testing.T) {
	b, got := startBroker(t)
	c := connect(t, paho.NewClientOptions().AddBroker("tcp://"+b.Addr()).SetClientID("pub"))
	defer c.Disconnect(100)

	c.Publish("radiomesh/v1/A1B2C3D4/rx", 0, false, `{"x":1}`).Wait()
	expect(t, got, message{"radiomesh/v1/A1B2C3D4/rx", `{"x":1}`}, 2*time.Second)
}

func TestLastWillPublished(t *testing.T) {
	b, got := startBroker(t)

	// The connection is kept so the test can cut it without sending DISCONNECT.
	var conn net.Conn
	opts := paho.NewClientOptions().AddBroker("tcp://"+b.Addr()).SetClientID("rm-hub-A1B2C3D4").
		SetKeepAlive(15*time.Second).SetAutoReconnect(false).
		SetWill("radiomesh/v1/A1B2C3D4/status", `{"online":false}`, 1, true).
		SetCustomOpenConnectionFn(func(uri *url.URL, _ paho.ClientOptions) (net.Conn, error) {
			c, err := net.Dial("tcp", uri.Host)
			conn = c
			return c, err
		})
	connect(t, opts)

	conn.Close()
	expect(t, got, message{"radiomesh/v1/A1B2C3D4/status", `{"online":false}`}, 30*time.Second)
}

func TestSecondClientReceives(t *testing.T) {
	b, _ := startBroker(t)
	sub := connect(t, paho.NewClientOptions().AddBroker("tcp://"+b.Addr()).SetClientID("sub"))
	defer sub.Disconnect(100)
	received := make(chan message, 1)
	tok := sub.Subscribe("radiomesh/#", 0, func(_ paho.Client, m paho.Message) {
		received <- message{m.Topic(), string(m.Payload())}
	})
	if !tok.WaitTimeout(5*time.Second) || tok.Error() != nil {
		t.Fatalf("subscribe: %v", tok.Error())
	}

	pub := connect(t, paho.NewClientOptions().AddBroker("tcp://"+b.Addr()).SetClientID("pub"))
	defer pub.Disconnect(100)
	pub.Publish("radiomesh/v1/A1B2C3D4/rx", 0, false, "hello").Wait()

	expect(t, received, message{"radiomesh/v1/A1B2C3D4/rx", "hello"}, 2*time.Second)
}

func TestAddrInUse(t *testing.T) {
	b, _ := startBroker(t)
	if _, err := Start(b.Addr(), func(string, []byte) {}); err == nil {
		t.Error("starting a second broker on the same address did not fail")
	}
}

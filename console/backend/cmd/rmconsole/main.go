// Command rmconsole is the RadioMesh Console backend: an MQTT broker for hubs, a store,
// and the HTTP API and web app, in one program.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"radiomesh/console/backend/internal/api"
	"radiomesh/console/backend/internal/broker"
	"radiomesh/console/backend/internal/ingest"
	"radiomesh/console/backend/internal/store"
)

func main() {
	httpAddr := flag.String("http", ":8080", "address of the web app and HTTP API")
	mqttAddr := flag.String("mqtt", ":1883", "address of the MQTT broker hubs connect to")
	dataDir := flag.String("data", "./rmconsole-data", "directory for the console's data")
	flag.Parse()

	if err := run(*httpAddr, *mqttAddr, *dataDir); err != nil {
		log.Fatalf("rmconsole: %v", err)
	}
}

func run(httpAddr, mqttAddr, dataDir string) error {
	st, err := store.Open(dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	a := api.New(st)
	in := ingest.New(st, a.Publish, time.Now)

	httpListener, err := net.Listen("tcp", httpAddr)
	if err != nil {
		return listenError(err, "web app", httpAddr, "--http")
	}
	b, err := broker.Start(mqttAddr, in.Handle)
	if err != nil {
		httpListener.Close()
		return listenError(err, "MQTT broker", mqttAddr, "--mqtt")
	}
	defer b.Close()

	server := &http.Server{Handler: a.Handler(), ReadHeaderTimeout: 10 * time.Second}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(httpListener) }()

	log.Printf("rmconsole: http=%s mqtt=%s data=%s", httpListener.Addr(), b.Addr(), dataDir)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	log.Printf("rmconsole: shutting down")
	a.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// listenError says what to do when an address cannot be listened on.
func listenError(err error, what, addr, flagName string) error {
	if errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Errorf("cannot start the %s on %s: the address is already in use by another "+
			"program. Stop that program, or choose another address with %s <address>",
			what, addr, flagName)
	}
	return fmt.Errorf("cannot start the %s on %s: %w", what, addr, err)
}

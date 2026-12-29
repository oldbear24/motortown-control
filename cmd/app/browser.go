//go:build !desktop

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/runner"
	"github.com/oldbear24/motortown-control/internal/agent/ui"
)

func showError(err error) { fmt.Fprintln(os.Stderr, "Error:", err) }

// show serves the interface on this PC only. Requests are accepted only from its own page:
// the Host check stops DNS rebinding, and the header stops forms of other websites.
func show(ctx context.Context, o *options) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	o.engine.Say = func(text string) { fmt.Println("SAY", text) } // tests make no sound
	engine, err := runner.Open(o.engine)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", o.port))
	if err != nil {
		engine.Release()
		return err
	}
	host := listener.Addr().String()
	h := ui.New(engine, o.assets, func(url string) error { fmt.Println("OPEN", url); return nil })
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	if o.updates, err = newUpdates(o, engine, func() bool { return o.open }, quit); err != nil {
		listener.Close()
		engine.Release()
		return err
	}
	h.Updates = o.updates
	go o.updates.run(ctx)
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || (r.Method != http.MethodGet && r.Header.Get("X-Fleet-App") != "1") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})}
	go func() { _ = server.Serve(listener) }()
	fmt.Println("READY http://" + host)
	err = engine.Run(ctx)
	_ = server.Close()
	return err
}

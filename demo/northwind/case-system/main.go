// The Northwind Housing Agency's case system (AURO-117): a fictional upstream
// MCP server that AURO-114's gateway route reaches. It's the demo client's
// system, not part of Auro, so it lives under demo/ rather than cmd/. It holds
// fictional cases only, in memory, and has no authentication by contract: only
// the stack's own network reaches it.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	check := flag.Bool("healthcheck", false, "exit 0 when the server at ADDR accepts a connection")
	flag.Parse()
	addr := cmp.Or(os.Getenv("ADDR"), ":8090")

	// The image has no shell, so the container's healthcheck runs the binary.
	if *check {
		target := addr
		if strings.HasPrefix(target, ":") {
			target = "127.0.0.1" + target
		}
		conn, err := net.DialTimeout("tcp", target, 2*time.Second)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		_ = conn.Close()
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	srv := newHTTPServer(addr, newServer(logger))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// On SIGTERM, a deploy or a UAT reset, requests in flight get 5 seconds to
	// finish, and main waits for them, so an update that ran keeps its answer.
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	logger.Info("case_system.listening", slog.String("addr", addr))
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("case_system.failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	<-stopped
}

// newHTTPServer answers HTTP/1.1 and HTTP/2 with prior knowledge (h2c), as
// AURO-114's stub does, because nobody has recorded which one the gateway uses
// to reach an MCP target.
func newHTTPServer(addr string, h http.Handler) *http.Server {
	p := new(http.Protocols)
	p.SetHTTP1(true)
	p.SetUnencryptedHTTP2(true)
	// Every phase has a limit, so a slow or idle connection can't stay open for
	// good: the server takes requests from anyone on the stack's network.
	return &http.Server{
		Addr: addr, Handler: h, Protocols: p,
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
	}
}

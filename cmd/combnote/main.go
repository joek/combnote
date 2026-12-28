// Command combnote runs the CombNote server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/joek/combnote/internal/blob"
	"github.com/joek/combnote/internal/config"
	"github.com/joek/combnote/internal/server"
	"github.com/joek/combnote/internal/store"
	"github.com/joek/combnote/web"
)

// version is set when a release is built.
var version = "dev"

func main() {
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	var err error
	switch command {
	case "serve":
		err = serve()
	case "healthcheck":
		err = healthcheck()
	case "version":
		fmt.Println(version)
	default:
		err = fmt.Errorf("unknown command %q; use serve, healthcheck or version", command)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "combnote:", err)
		os.Exit(1)
	}
}

func serve() error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	c, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, c.DataDir)
	if err != nil {
		return err
	}
	defer db.Close()

	blobs, err := blob.Open(filepath.Join(c.DataDir, "blobs"))
	if err != nil {
		return err
	}
	defer blobs.Close()

	app := server.New(c, db, blobs, web.Files())
	app.Version = version
	handler, err := app.Handler()
	if err != nil {
		return err
	}
	go app.CleanUp(ctx)

	srv := &http.Server{
		Addr: c.Listen, Handler: handler,
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, WriteTimeout: time.Minute, IdleTimeout: 2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("server started", "version", version, "listen", c.Listen, "publicURL", c.PublicURL)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shut down: %w", err)
	}
	return nil
}

// healthcheck is used by Docker, because the image contains no shell or curl.
func healthcheck() error {
	host, port, err := net.SplitHostPort(config.Listen())
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz returned %s", res.Status)
	}
	return nil
}

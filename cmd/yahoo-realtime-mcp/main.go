package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/TakashiSasaki/yahoo-realtime-mcp/internal/server"
	"github.com/TakashiSasaki/yahoo-realtime-mcp/internal/version"
	"github.com/TakashiSasaki/yahoo-realtime-mcp/internal/yahoo"
)

func main() {
	var (
		httpAddr    = flag.String("http", strings.TrimSpace(os.Getenv("YAHOO_REALTIME_MCP_HTTP")), "Listen address for Streamable HTTP transport (e.g. 127.0.0.1:8799); if empty, uses stdio")
		showVersion = flag.Bool("version", false, "Print version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(version.String())
		return
	}

	client := yahoo.NewClient()
	if ua := strings.TrimSpace(os.Getenv("YAHOO_REALTIME_USER_AGENT")); ua != "" {
		client.UserAgent = ua
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *httpAddr == "" {
		if err := server.ServeStdio(ctx, client); err != nil && !errors.Is(err, context.Canceled) {
			log.Fatalf("stdio server error: %v", err)
		}
		return
	}

	httpServer := &http.Server{
		Addr:              *httpAddr,
		Handler:           server.NewHTTPHandler(client),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("yahoo-realtime-mcp %s listening on http://%s/mcp", version.String(), *httpAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatalf("http server error: %v", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("http shutdown error: %v", err)
		}
	}
}

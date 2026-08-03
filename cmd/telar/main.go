// Command telar runs the local telar server: a browser UI for turning
// platform design documents into Obsidian vault notes, backed by the
// internal/pipeline ingestion pipeline exposed at POST /api/pipeline/run.
package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"telar/internal/config"
	"telar/internal/liteparse"
	"telar/internal/server"
	"telar/internal/vaultstore"
)

func main() {
	port := flag.Int("port", 8787, "HTTP listen port")
	vaultDir := flag.String("vault", "", "vault folder to open on startup (default: last-used vault, if any)")
	noOpen := flag.Bool("no-open", false, "do not auto-open the browser on startup")
	litBin := flag.String("lit-bin", "", "path to the liteparse `lit` binary (default: ~/.cache/telar/bin/lit)")
	flag.Parse()

	if *litBin == "" {
		if path, err := liteparse.EnsureInstalled(); err != nil {
			log.Printf("warning: could not auto-install lit binary: %v (will retry on next pipeline run)", err)
		} else {
			log.Printf("lit binary ready at %s", path)
		}
	}

	cfg := config.Load(*port)

	store := vaultstore.New()
	if *vaultDir != "" {
		if _, err := store.Switch(*vaultDir); err != nil {
			log.Fatalf("open vault %q: %v", *vaultDir, err)
		}
	} else {
		store.Init()
	}

	router, err := server.NewRouter(*litBin, store)
	if err != nil {
		log.Fatalf("build router: %v", err)
	}

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	srv := &http.Server{Handler: router}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	if _, dir, _, ok := store.Current(); ok {
		log.Printf("telar listening on http://%s (vault=%s)", cfg.Addr, dir)
	} else {
		log.Printf("telar listening on http://%s (no vault selected yet)", cfg.Addr)
	}

	if !*noOpen {
		if err := server.OpenBrowser("http://" + cfg.Addr); err != nil {
			log.Printf("warning: could not auto-open browser: %v", err)
		}
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}

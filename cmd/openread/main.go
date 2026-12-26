// Command openread runs the self-hosted OpenRead backend.
package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"openread/internal/config"
	"openread/internal/db"
	"openread/internal/ecdict"
	"openread/internal/httpapi"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		log.Fatalf("create data dir %q: %v", cfg.DataDir, err)
	}

	conn, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer conn.Close()

	if cfg.EcdictPath != "" {
		var count int
		if err := conn.QueryRow(`SELECT COUNT(*) FROM words`).Scan(&count); err != nil {
			log.Fatalf("check dictionary: %v", err)
		}
		if count == 0 {
			log.Printf("importing ECDICT dictionary from %s (first run)", cfg.EcdictPath)
			if err := ecdict.Import(conn, cfg.EcdictPath); err != nil {
				log.Fatalf("import ecdict: %v", err)
			}
			log.Printf("ecdict import complete")
		} else {
			log.Printf("ecdict already imported (%d words), skipping", count)
		}
	}

	dictionary := conn
	if cfg.EcdictPath == "" {
		bundled, err := openBundledDictionary()
		if err != nil {
			log.Fatalf("open bundled ECDICT: %v", err)
		}
		if bundled != nil {
			defer bundled.Close()
			dictionary = bundled
			log.Print("using bundled ECDICT")
		}
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.NewWithDictionary(cfg, conn, dictionary),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("openread listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func openBundledDictionary() (*sql.DB, error) {
	const relativePath = "dictionary/ecdict.db"
	executable, err := os.Executable()
	if err == nil {
		dictionary, err := ecdict.OpenPrepared(filepath.Join(filepath.Dir(executable), relativePath))
		if !errors.Is(err, os.ErrNotExist) {
			return dictionary, err
		}
	}
	dictionary, err := ecdict.OpenPrepared(relativePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return dictionary, err
}

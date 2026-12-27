// Package mobile exposes the standalone reader to Android through gomobile.
package mobile

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"openread/internal/books"
	"openread/internal/db"
	"openread/internal/ecdict"
	"openread/internal/httpapi"
)

type SecretStore interface {
	Load() (string, error)
	Save(string) error
}

type Server struct {
	server     *http.Server
	database   *sql.DB
	dictionary *sql.DB
	origin     string
	token      string
	stop       sync.Once
}

func (s *Server) Origin() string { return s.origin }
func (s *Server) Token() string  { return s.token }

func Start(dataDir, staging, assets, dictionaryPath string, secrets SecretStore, observeRequests bool) (*Server, error) {
	for _, dir := range []string{dataDir, staging, assets, dictionaryPath} {
		if !filepath.IsAbs(dir) {
			return nil, errors.New("Android resource paths must be absolute")
		}
	}
	if secrets == nil {
		return nil, errors.New("missing Android secret store")
	}
	if _, err := os.Stat(filepath.Join(assets, "index.html")); err != nil {
		return nil, fmt.Errorf("open reader UI: %w", err)
	}
	bookDir := filepath.Join(dataDir, "books")
	for _, dir := range []string{bookDir, staging} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	database, err := db.OpenLocal(filepath.Join(dataDir, "openread.db"))
	if err != nil {
		return nil, err
	}
	dictionary, err := ecdict.OpenPrepared(dictionaryPath)
	if err != nil {
		database.Close()
		return nil, err
	}
	if err := books.RecoverLocal(database, bookDir, staging); err != nil {
		dictionary.Close()
		database.Close()
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		dictionary.Close()
		database.Close()
		return nil, err
	}
	host, token := listener.Addr().String(), rand.Text()
	server := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		Handler: httpapi.NewLocal(database, dictionary, httpapi.LocalOptions{
			Host: host, Token: token, Assets: assets, Books: bookDir, Staging: staging, Secrets: secrets,
			ObserveRequests: observeRequests,
		}),
	}
	s := &Server{server: server, database: database, dictionary: dictionary, origin: "http://" + host, token: token}
	go func() { _ = server.Serve(listener) }()
	return s, nil
}

// VerifyDictionary checks that a previously installed dictionary can be reused.
func VerifyDictionary(filename string) error {
	dictionary, err := ecdict.OpenPrepared(filename)
	if err != nil {
		return err
	}
	defer dictionary.Close()
	var result string
	if err := dictionary.QueryRow(`PRAGMA quick_check(1)`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return errors.New("dictionary is damaged")
	}
	var word, phonetic, definition, translation, levels string
	return dictionary.QueryRow(`SELECT word, phonetic, definition, translation, levels FROM words LIMIT 1`).
		Scan(&word, &phonetic, &definition, &translation, &levels)
}

func (s *Server) Close() {
	s.stop.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.server.Shutdown(ctx); err != nil {
			_ = s.server.Close()
		}
		_ = s.dictionary.Close()
		_ = s.database.Close()
	})
}

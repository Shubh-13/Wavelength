package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"wavelength/server/internal/catalog"
	"wavelength/server/internal/server"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 10 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	path, err := catalogPath()
	if err != nil {
		return err
	}
	cat, err := catalog.Open(path)
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:              listenAddr(),
		Handler:           server.New(cat).Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- httpServer.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)

	log.Printf("listening on %s (catalog %s)", httpServer.Addr, path)

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		return httpServer.Shutdown(ctx)
	}
}

func listenAddr() string {
	addr := os.Getenv("WAVELENGTH_ADDR")
	if addr == "" {
		return ":8080"
	}
	if !strings.Contains(addr, ":") {
		return ":" + addr
	}
	return addr
}

// catalogPath returns the question-set file. WAVELENGTH_DATA, when set, is
// resolved to an absolute path. Otherwise the file is data/question-sets.json
// inside the server module, found by walking up from the working directory.
func catalogPath() (string, error) {
	if p := os.Getenv("WAVELENGTH_DATA"); p != "" {
		return filepath.Abs(p)
	}
	root, err := moduleRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "data", "question-sets.json"), nil
}

func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if isServerModule(filepath.Join(dir, "go.mod")) {
			return dir, nil
		}
		nested := filepath.Join(dir, "server")
		if isServerModule(filepath.Join(nested, "go.mod")) {
			return nested, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("set WAVELENGTH_DATA or run from the wavelength server module")
		}
		dir = parent
	}
}

func isServerModule(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		return line == "module wavelength/server"
	}
	return false
}

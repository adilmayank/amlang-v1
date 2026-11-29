package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultWebPort = "8787"
const maxSourceBytes = 1 << 20

//go:embed web
var webAssets embed.FS

func serveWeb() error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	samples, err := findSamplesDirectory(cwd)
	if err != nil {
		return err
	}
	port := os.Getenv("AMLANG_WEB_PORT")
	if port == "" {
		port = defaultWebPort
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           newWebHandler(samples),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf("amlang workbench: http://%s\n", listener.Addr())
	return server.Serve(listener)
}

func findSamplesDirectory(dir string) (string, error) {
	for {
		candidate := filepath.Join(dir, "code-samples")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("code-samples directory not found")
		}
		dir = parent
	}
}

func newWebHandler(samples string) http.Handler {
	assets, _ := fs.Sub(webAssets, "web")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, assets, "index.html")
	})
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServerFS(assets)))
	mux.HandleFunc("GET /api/samples", func(w http.ResponseWriter, r *http.Request) {
		entries, err := os.ReadDir(samples)
		if err != nil {
			http.Error(w, "Could not list code-samples.", http.StatusInternalServerError)
			return
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			if entry.Type().IsRegular() && isSampleName(entry.Name()) {
				names = append(names, entry.Name())
			}
		}
		writeJSON(w, names)
	})
	mux.HandleFunc("GET /api/samples/{name}", func(w http.ResponseWriter, r *http.Request) {
		serveSample(w, samples, r.PathValue("name"))
	})
	mux.HandleFunc("POST /api/run", handleWebRun)
	return mux
}

func isSampleName(name string) bool {
	return filepath.Base(name) == name && strings.EqualFold(filepath.Ext(name), ".aml")
}

func serveSample(w http.ResponseWriter, samples, name string) {
	if !isSampleName(name) {
		http.Error(w, "Sample not found.", http.StatusNotFound)
		return
	}
	root, err := os.OpenRoot(samples)
	if err != nil {
		http.Error(w, "Could not open code-samples.", http.StatusInternalServerError)
		return
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "Sample not found.", http.StatusNotFound)
		return
	}
	if info.Size() > maxSourceBytes {
		http.Error(w, "Sample exceeds 1 MiB.", http.StatusRequestEntityTooLarge)
		return
	}
	file, err := root.Open(name)
	if err != nil {
		http.Error(w, "Could not read the sample.", http.StatusInternalServerError)
		return
	}
	defer file.Close()
	source, err := io.ReadAll(io.LimitReader(file, maxSourceBytes+1))
	if err != nil {
		http.Error(w, "Could not read the sample.", http.StatusInternalServerError)
		return
	}
	if len(source) > maxSourceBytes {
		http.Error(w, "Sample exceeds 1 MiB.", http.StatusRequestEntityTooLarge)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(source)
}

func handleWebRun(w http.ResponseWriter, r *http.Request) {
	source, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSourceBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "Source exceeds 1 MiB.", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Could not read the source.", http.StatusBadRequest)
		return
	}
	var out bytes.Buffer
	var report runReport
	if err := runProgram(source, &out, &report); err != nil {
		report.Error = err.Error()
	}
	report.Output = out.String()
	writeJSON(w, report)
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(value)
}

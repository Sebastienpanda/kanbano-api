// Command openapi writes the OpenAPI spec of the API to a file, for the
// front's type generation (Orval) without running the server:
//
//	go run ./cmd/openapi                  (-> openapi.json)
//	go run ./cmd/openapi -o openapi.yaml  (YAML when the extension is .yaml)
//
// The file is left untouched when the spec did not change, so a watcher on it
// only fires on a real change.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"kanbano-api/internal/routes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
)

func main() {
	out := flag.String("o", "openapi.json", "output file (.json, .yaml or .yml)")
	flag.Parse()

	// The spec is only served outside production.
	if err := os.Unsetenv("APP_ENV"); err != nil {
		fmt.Fprintf(os.Stderr, "openapi: %v\n", err)
		os.Exit(1)
	}
	r := routes.SetupRouter(nil, nil)

	path := "/api/v1/openapi.json"
	if ext := filepath.Ext(*out); ext == ".yaml" || ext == ".yml" {
		path = "/api/v1/openapi.yaml"
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		fmt.Fprintf(os.Stderr, "openapi: GET %s answered %d\n", path, rec.Code)
		os.Exit(1)
	}

	spec := rec.Body.Bytes()
	if current, err := os.ReadFile(*out); err == nil && bytes.Equal(current, spec) {
		fmt.Printf("%s unchanged\n", *out)
		return
	}
	// The spec is public and read by the front's tooling: world-readable on purpose.
	if err := os.WriteFile(*out, spec, 0o644); err != nil { //nolint:gosec // public, non-sensitive file
		fmt.Fprintf(os.Stderr, "openapi: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("%s written\n", *out)
}

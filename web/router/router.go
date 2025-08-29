package router

import (
    "net/http"

    "github.com/mcpdb/mcpdb/web/handlers"
)

// Options controls router construction.
type Options struct {
    // StaticDir is not used here; reserved for future expansion.
    StaticDir string
}

// BuildAPI assembles the API routes on a new ServeMux.
// It expects to be mounted under the "/api" prefix.
func BuildAPI(deps handlers.Deps) *http.ServeMux {
    mux := http.NewServeMux()

    mux.HandleFunc("/health", handlers.Health(deps))
    mux.HandleFunc("/providers", handlers.Providers(deps))
    mux.HandleFunc("/databases", handlers.Databases(deps))
    mux.HandleFunc("/query", handlers.Query(deps))
    mux.HandleFunc("/schema", handlers.Schema(deps))
    mux.HandleFunc("/history", handlers.History(deps))
    mux.HandleFunc("/favorites", handlers.Favorites(deps))
    mux.HandleFunc("/backup", handlers.Backup(deps))
    mux.HandleFunc("/metrics", handlers.Metrics(deps))

    return mux
}


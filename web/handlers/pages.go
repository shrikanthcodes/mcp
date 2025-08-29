package handlers

import (
    "net/http"
)

// PageRenderer provides HTML for UI pages.
type PageRenderer interface {
    DashboardHTML() string
    QueryHTML() string
    SchemaHTML() string
    HistoryHTML() string
    SettingsHTML() string
    MonitoringHTML() string
}

// PageDeps contains dependencies for UI pages.
type PageDeps struct {
    Renderer PageRenderer
}

func DashboardPage(d PageDeps) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet { http.Error(w, "Method not allowed", http.StatusMethodNotAllowed); return }
        w.Header().Set("Content-Type", "text/html")
        w.Write([]byte(d.Renderer.DashboardHTML()))
    }
}

func QueryPage(d PageDeps) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet { http.Error(w, "Method not allowed", http.StatusMethodNotAllowed); return }
        w.Header().Set("Content-Type", "text/html")
        w.Write([]byte(d.Renderer.QueryHTML()))
    }
}

func SchemaPage(d PageDeps) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet { http.Error(w, "Method not allowed", http.StatusMethodNotAllowed); return }
        w.Header().Set("Content-Type", "text/html")
        w.Write([]byte(d.Renderer.SchemaHTML()))
    }
}

func HistoryPage(d PageDeps) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet { http.Error(w, "Method not allowed", http.StatusMethodNotAllowed); return }
        w.Header().Set("Content-Type", "text/html")
        w.Write([]byte(d.Renderer.HistoryHTML()))
    }
}

func SettingsPage(d PageDeps) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet { http.Error(w, "Method not allowed", http.StatusMethodNotAllowed); return }
        w.Header().Set("Content-Type", "text/html")
        w.Write([]byte(d.Renderer.SettingsHTML()))
    }
}

func MonitoringPage(d PageDeps) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodGet { http.Error(w, "Method not allowed", http.StatusMethodNotAllowed); return }
        w.Header().Set("Content-Type", "text/html")
        w.Write([]byte(d.Renderer.MonitoringHTML()))
    }
}


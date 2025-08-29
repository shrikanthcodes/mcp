package middleware

import (
    "net/http"
)

// Middleware wraps an http.Handler with additional behavior.
type Middleware func(http.Handler) http.Handler

// Chain applies middlewares in order around the given handler.
func Chain(h http.Handler, m ...Middleware) http.Handler {
    for i := len(m) - 1; i >= 0; i-- {
        h = m[i](h)
    }
    return h
}

// Noop is a placeholder middleware that passes through unchanged.
func Noop() Middleware { return func(next http.Handler) http.Handler { return next } }


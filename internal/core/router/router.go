// Package router adds prefix groups and middleware stacks on top of
// net/http's method-aware ServeMux (same idea as bgv's resource()).
package router

import (
	"net/http"
	"strings"
)

type Middleware func(http.Handler) http.Handler

// Chain applies middleware so the first one runs first.
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

type Router struct {
	mux    *http.ServeMux
	prefix string
	mws    []Middleware
}

func New() *Router { return &Router{mux: http.NewServeMux()} }

// Group returns a router whose routes get prefix and mws added.
func (r *Router) Group(prefix string, mws ...Middleware) *Router {
	all := append(append([]Middleware{}, r.mws...), mws...)
	return &Router{mux: r.mux, prefix: r.prefix + prefix, mws: all}
}

// Handle registers "METHOD /path" (path relative to the group prefix).
// Extra middleware applies to this route only, e.g. a permission check.
func (r *Router) Handle(pattern string, h http.HandlerFunc, mws ...Middleware) {
	method, path, ok := strings.Cut(pattern, " ")
	if !ok {
		panic("router: pattern must be \"METHOD /path\": " + pattern)
	}
	all := append(append([]Middleware{}, r.mws...), mws...)
	r.mux.Handle(method+" "+r.prefix+path, Chain(h, all...))
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) { r.mux.ServeHTTP(w, req) }

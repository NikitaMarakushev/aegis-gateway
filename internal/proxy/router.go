package proxy

import (
	"net/http"
	"strings"
)

type Router struct {
	routes []routeEntry
}

type routeEntry struct {
	path    string
	backend string
	handler http.Handler
}

func NewRouter() *Router {
	return &Router{
		routes: make([]routeEntry, 0),
	}
}

func (r *Router) AddRoute(path, backend string, handler http.Handler) {
	r.routes = append(r.routes, routeEntry{
		path:    path,
		backend: backend,
		handler: handler,
	})
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	var bestMatch *routeEntry
	bestMatchLen := 0

	for i := range r.routes {
		route := &r.routes[i]
		if strings.HasPrefix(req.URL.Path, route.path) {
			if len(route.path) > bestMatchLen {
				bestMatch = route
				bestMatchLen = len(route.path)
			}
		}
	}

	if bestMatch == nil {
		http.Error(w, "No route found", http.StatusNotFound)
		return
	}

	bestMatch.handler.ServeHTTP(w, req)
}
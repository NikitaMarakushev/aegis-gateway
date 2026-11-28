package proxy

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

type ProxyHandler struct {
	proxy   *httputil.ReverseProxy
	backend *url.URL
	logger  *slog.Logger
}

func NewProxyHandler(backendURL string, timeout time.Duration, logger *slog.Logger) (*ProxyHandler, error) {
	backend, err := url.Parse(backendURL)
	if err != nil {
		return nil, err
	}

	proxy := httputil.NewSingleHostReverseProxy(backend)

	baseTransport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
	}

	proxy.Transport = newCBTransport(backendURL, baseTransport)

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		logger.Error("proxy error", "backend", backendURL, "error", err)
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
	}

	return &ProxyHandler{
		proxy:   proxy,
		backend: backend,
		logger:  logger,
	}, nil
}

func (h *ProxyHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.logger.Info("proxying request",
		"method", r.Method,
		"path", r.URL.Path,
		"backend", h.backend.String(),
	)

	h.proxy.ServeHTTP(w, r)
}
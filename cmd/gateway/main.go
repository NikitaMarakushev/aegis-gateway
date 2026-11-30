package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
 	_ "net/http/pprof"
	"github.com/NikitaMarakushev/aegis-gateway/internal/cluster"
	"github.com/NikitaMarakushev/aegis-gateway/internal/config"
	"github.com/NikitaMarakushev/aegis-gateway/internal/middleware"
	"github.com/NikitaMarakushev/aegis-gateway/internal/observability"
	"github.com/NikitaMarakushev/aegis-gateway/internal/proxy"
	"github.com/NikitaMarakushev/aegis-gateway/internal/ratelimit"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	telemetryShutdown, err := observability.InitTelemetry(context.Background(), logger)
	if err != nil {
		logger.Error("failed to init telemetry", "error", err)
		os.Exit(1)
	}
	defer telemetryShutdown()

	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "configs/routes.yaml"
	}
	
	cfg, err := config.Load(configPath)
	if err != nil {
		logger.Error("failed to load config", "error", err, "path", configPath)
		os.Exit(1)
	}

	gossipPort := cfg.Server.Port + 1000
	joinAddr := os.Getenv("JOIN_ADDR")
	
	clus, err := cluster.NewCluster(gossipPort, joinAddr, logger)
	if err != nil {
		logger.Error("failed to init cluster", "error", err)
		os.Exit(1)
	}

	distLimiter := ratelimit.NewDistributedLimiter(clus.ClusterSize, 100)

	router := proxy.NewRouter()
	for _, route := range cfg.Routes {
		handler, err := proxy.NewProxyHandler(route.Backend, route.Timeout, logger)
		if err != nil {
			logger.Error("failed to create proxy handler", "path", route.Path, "error", err)
			os.Exit(1)
		}
		router.AddRoute(route.Path, route.Backend, handler)
		logger.Info("route registered", "path", route.Path, "backend", route.Backend)
	}

	var httpHandler http.Handler = router
	httpHandler = observability.TracingMiddleware(httpHandler)
	httpHandler = middleware.RequestID(httpHandler)
	httpHandler = middleware.RateLimitMiddleware(distLimiter, logger)(httpHandler)
	httpHandler = middleware.Logging(logger)(httpHandler)

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	server := &http.Server{
		Addr:         addr,
		Handler:      httpHandler,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	debugPort := cfg.Server.Port + 10000
	go func() {
		logger.Info("starting debug server", "addr", fmt.Sprintf(":%d", debugPort))
		if err := http.ListenAndServe(fmt.Sprintf(":%d", debugPort), nil); err != nil {
			logger.Error("debug server error", "error", err)
		}
	}()

	go func() {
		logger.Info("starting server", "addr", addr, "gossip_port", gossipPort)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error("server forced to shutdown", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped")
}
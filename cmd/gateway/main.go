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

	"github.com/NikitaMarakushev/aegis-gateway/internal/cluster"
	"github.com/NikitaMarakushev/aegis-gateway/internal/config"
	"github.com/NikitaMarakushev/aegis-gateway/internal/middleware"
	"github.com/NikitaMarakushev/aegis-gateway/internal/observability"
	"github.com/NikitaMarakushev/aegis-gateway/internal/ratelimit"
)

type dynamicRouterHandler struct {
	manager *config.Manager
}

func (h *dynamicRouterHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	router := h.manager.GetRouter()
	if router == nil {
		http.Error(w, "Router not initialized", http.StatusServiceUnavailable)
		return
	}
	router.ServeHTTP(w, r)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	// 1. Телеметрия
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

	cfgManager, err := config.NewManager(configPath, logger)
	if err != nil {
		logger.Error("failed to init config manager", "error", err)
		os.Exit(1)
	}

	if err := cfgManager.StartWatcher(); err != nil {
		logger.Error("failed to start config watcher", "error", err)
		os.Exit(1)
	}

	initialCfg, _ := config.Load(configPath) 
	gossipPort := initialCfg.Server.Port + 1000
	joinAddr := os.Getenv("JOIN_ADDR")
	
	clus, err := cluster.NewCluster(gossipPort, joinAddr, logger)
	if err != nil {
		logger.Error("failed to init cluster", "error", err)
		os.Exit(1)
	}

	distLimiter := ratelimit.NewDistributedLimiter(clus.ClusterSize, 100)

	var httpHandler http.Handler = &dynamicRouterHandler{manager: cfgManager}
	
	httpHandler = observability.TracingMiddleware(httpHandler)
	httpHandler = middleware.RequestID(httpHandler)
	httpHandler = middleware.RateLimitMiddleware(distLimiter, logger)(httpHandler)
	httpHandler = middleware.Logging(logger)(httpHandler)

	addr := fmt.Sprintf(":%d", initialCfg.Server.Port)
	server := &http.Server{
		Addr:         addr,
		Handler:      httpHandler,
		ReadTimeout:  initialCfg.Server.ReadTimeout,
		WriteTimeout: initialCfg.Server.WriteTimeout,
	}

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
	
	if err := clus.Leave(2 * time.Second); err != nil {
		logger.Error("failed to leave cluster gracefully", "error", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Error("server forced to shutdown", "error", err)
		os.Exit(1)
	}
	
	telemetryShutdown()
	logger.Info("server stopped")
}
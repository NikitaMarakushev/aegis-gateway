package config

import (
	"log/slog"
	"path/filepath"
	"sync/atomic"

	"github.com/fsnotify/fsnotify"
	"github.com/NikitaMarakushev/aegis-gateway/internal/proxy"
)

type Manager struct {
	currentRouter atomic.Pointer[proxy.Router]
	configPath    string
	logger        *slog.Logger
}

func NewManager(configPath string, logger *slog.Logger) (*Manager, error) {
	m := &Manager{
		configPath: configPath,
		logger:     logger,
	}

	if err := m.reload(); err != nil {
		return nil, err
	}

	return m, nil
}

func (m *Manager) GetRouter() *proxy.Router {
	return m.currentRouter.Load()
}

func (m *Manager) reload() error {
	cfg, err := Load(m.configPath)
	if err != nil {
		return err
	}

	newRouter := proxy.NewRouter()
	for _, route := range cfg.Routes {
		handler, err := proxy.NewProxyHandler(route.Backend, route.Timeout, m.logger)
		if err != nil {
			return err
		}
		newRouter.AddRoute(route.Path, route.Backend, handler)
	}

	m.currentRouter.Store(newRouter)
	m.logger.Info("configuration reloaded successfully", "path", m.configPath)
	
	return nil
}

func (m *Manager) StartWatcher() error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}

	dir := filepath.Dir(m.configPath)
	if err := watcher.Add(dir); err != nil {
		return err
	}

	go func() {
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}

				if event.Name == m.configPath && (event.Has(fsnotify.Write) || event.Has(fsnotify.Create)) {
					m.logger.Info("config file changed, triggering reload", "file", event.Name)
					if err := m.reload(); err != nil {
						m.logger.Error("failed to reload config", "error", err)
					}
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				m.logger.Error("watcher error", "error", err)
			}
		}
	}()

	m.logger.Info("config watcher started", "directory", dir)
	return nil
}
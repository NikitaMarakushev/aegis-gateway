package cluster

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/hashicorp/memberlist"
)

type State struct {
	NodeName    string `json:"node_name"`
	RequestRate int    `json:"request_rate"` 
}

type Cluster struct {
	list       *memberlist.Memberlist
	localState State
	mu         sync.RWMutex
	logger     *slog.Logger
}

func NewCluster(port int, joinAddr string, logger *slog.Logger) (*Cluster, error) {
	hostname, _ := os.Hostname()
	nodeName := fmt.Sprintf("%s-%d", hostname, port)

	cfg := memberlist.DefaultLocalConfig()
	cfg.Name = nodeName
	cfg.BindPort = port
	cfg.BindAddr = "127.0.0.1"
	cfg.Logger = slog.NewLogLogger(logger.Handler(), slog.LevelDebug)

	c := &Cluster{
		localState: State{
			NodeName:    nodeName,
			RequestRate: 0,
		},
		logger: logger,
	}

	cfg.Delegate = &delegate{c: c}

	list, err := memberlist.Create(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create memberlist: %w", err)
	}
	c.list = list

	if joinAddr != "" {
		_, err := list.Join([]string{joinAddr})
		if err != nil {
			logger.Warn("failed to join cluster", "join_addr", joinAddr, "error", err)
		} else {
			logger.Info("successfully joined cluster", "join_addr", joinAddr)
		}
	} else {
		logger.Info("started as first node in cluster")
	}

	go c.backgroundSync()

	return c, nil
}

func (c *Cluster) ClusterSize() int {
	return c.list.NumMembers()
}

func (c *Cluster) IncrementRate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.localState.RequestRate++
}

func (c *Cluster) backgroundSync() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		c.mu.Lock()
		c.logger.Info("cluster state", "node", c.localState.NodeName, "members", c.ClusterSize(), "local_rate", c.localState.RequestRate)
		c.localState.RequestRate = 0
		c.mu.Unlock()
	}
}

type delegate struct {
	c *Cluster
}

func (d *delegate) NodeMeta(limit int) []byte {
	d.c.mu.RLock()
	defer d.c.mu.RUnlock()
	data, _ := json.Marshal(d.c.localState)
	return data
}

func (d *delegate) NotifyMsg([]byte) {}

func (d *delegate) GetBroadcasts(overhead, limit int) [][]byte {
	return nil 
}

func (d *delegate) LocalState(join bool) []byte {
	return d.NodeMeta(0)
}

func (d *delegate) MergeRemoteState(buf []byte, join bool) {

}
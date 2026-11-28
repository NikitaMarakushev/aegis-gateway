package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type DistributedLimiter struct {
	clusterSize func() int
	globalLimit int
	limiters    map[string]*rate.Limiter
	mu          sync.RWMutex
}

func NewDistributedLimiter(clusterSizeFunc func() int, globalLimit int) *DistributedLimiter {
	return &DistributedLimiter{
		clusterSize: clusterSizeFunc,
		globalLimit: globalLimit,
		limiters:    make(map[string]*rate.Limiter),
	}
}

func (d *DistributedLimiter) getLimiter(route string) *rate.Limiter {
	d.mu.RLock()
	limiter, exists := d.limiters[route]
	d.mu.RUnlock()

	if exists {
		return limiter
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if limiter, exists = d.limiters[route]; exists {
		return limiter
	}

	size := d.clusterSize()
	if size == 0 {
		size = 1
	}

	localLimit := d.globalLimit / size
	if localLimit == 0 {
		localLimit = 1
	}

	limiter = rate.NewLimiter(rate.Every(time.Second/time.Duration(localLimit)), localLimit)
	d.limiters[route] = limiter

	return limiter
}

func (d *DistributedLimiter) Allow(route string) bool {
	return d.getLimiter(route).Allow()
}
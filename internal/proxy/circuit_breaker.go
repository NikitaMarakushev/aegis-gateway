package proxy

import (
	"net/http"
	"time"

	"github.com/sony/gobreaker"
)

type cbTransport struct {
	base http.RoundTripper
	cb   *gobreaker.CircuitBreaker
}

func newCBTransport(backendURL string, base http.RoundTripper) http.RoundTripper {
	cb := gobreaker.NewCircuitBreaker(gobreaker.Settings{
		Name:        "cb-" + backendURL,
		MaxRequests: 3,
		Interval:    10 * time.Second,
		Timeout:     10 * time.Second,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			return counts.ConsecutiveFailures > 5
		},
		OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
		},
	})

	return &cbTransport{
		base: base,
		cb:   cb,
	}
}

func (t *cbTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	result, err := t.cb.Execute(func() (interface{}, error) {
		return t.base.RoundTrip(req)
	})
	
	if err != nil {
		return nil, err
	}
	
	return result.(*http.Response), nil
}
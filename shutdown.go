package wsfn

import (
	"context"
	"errors"
	"net/http"
	"sync"
)

// serverSet remembers the http.Server values a WebService is running so that
// Shutdown can reach them, and whether Shutdown has been asked for, so a
// Shutdown that arrives before Run has its listeners up is not lost.
type serverSet struct {
	mu      sync.Mutex
	servers []*http.Server
	closed  bool
}

// add records the servers about to run. It reports false when Shutdown has
// already been called, in which case nothing should be started.
func (s *serverSet) add(servers ...*http.Server) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.servers = append(s.servers, servers...)
	return true
}

// Shutdown stops the web service gracefully: it stops listening, then waits for
// the requests being answered to finish, or for ctx to end, whichever comes
// first. After it, Run returns nil. A program that embeds wsfn calls it from
// its signal handler before closing whatever its handlers use (datasetd closes
// its collections on SIGTERM). It is safe to call before Run has started
// listening, and more than once; a call that comes before Run stops Run from
// serving at all.
//
// @param ctx {context.Context} how long to wait for requests in flight
// @returns {error} nil, or the first error from stopping a listener (ctx's error when it ran out)
// @example
//
//	go func() { <-sigs; ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second); defer cancel(); ws.Shutdown(ctx) }()
//	err := ws.Run()
func (w *WebService) Shutdown(ctx context.Context) error {
	w.running.mu.Lock()
	w.running.closed = true
	servers := append([]*http.Server(nil), w.running.servers...)
	w.running.mu.Unlock()
	var first error
	for _, srv := range servers {
		if err := srv.Shutdown(ctx); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// serveResult turns what a server's ListenAndServe returned into what Run
// returns: a server that was shut down is not an error.
func serveResult(err error) error {
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return classifyListen(err)
}

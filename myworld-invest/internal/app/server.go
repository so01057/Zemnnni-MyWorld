package app

import (
	"net/http"
	"time"
)

const (
	// headerTimeout is how long a client may take to send the headers of a request.
	headerTimeout = 10 * time.Second
	// idleTimeout is how long a kept-alive connection may wait for its next request. It does not
	// count while a request is being answered, so it ends no dashboard stream.
	idleTimeout = 120 * time.Second
)

// Server is the HTTP server of the service. It has no WriteTimeout: that would end every dashboard
// stream after a fixed time. A stream sets a deadline on each of its writes instead
// (dashboard.StreamWriteLimit).
func Server(addr string, h http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: headerTimeout, IdleTimeout: idleTimeout}
}

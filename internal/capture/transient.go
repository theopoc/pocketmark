package capture

import (
	"context"
	"errors"
	"io"
	"net"
	"syscall"
)

// Transient reports whether a failed capture may succeed later unchanged: a
// timeout, a dropped or refused connection, a temporary DNS failure, or an HTTP
// status that asks the client to come back. Refused destinations, invalid URLs,
// other client errors and unsupported content are permanent.
func Transient(err error) bool {
	if err == nil {
		return false
	}
	var status *HTTPStatusError
	if errors.As(err, &status) {
		switch status.StatusCode {
		case 408, 425, 429, 500, 502, 503, 504:
			return true
		}
		return false
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return dns.IsTimeout || dns.IsTemporary
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

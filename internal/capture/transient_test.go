package capture

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"syscall"
	"testing"

	"pocketmark/internal/fault"
)

func TestTransient(t *testing.T) {
	timeout := &url.Error{Op: "Get", URL: "https://example.com", Err: &net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded}}
	for name, tc := range map[string]struct {
		err  error
		want bool
	}{
		"nil":               {nil, false},
		"429":               {&HTTPStatusError{StatusCode: 429}, true},
		"503 wrapped":       {fault.Wrap("capture.http", &HTTPStatusError{StatusCode: 503}), true},
		"404":               {&HTTPStatusError{StatusCode: 404}, false},
		"403":               {&HTTPStatusError{StatusCode: 403}, false},
		"deadline":          {fault.Wrap("capture.http", context.DeadlineExceeded), true},
		"client timeout":    {timeout, true},
		"refused":           {&url.Error{Op: "Get", Err: &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}}, true},
		"reset":             {fmt.Errorf("read: %w", syscall.ECONNRESET), true},
		"truncated":         {io.ErrUnexpectedEOF, true},
		"dns temporary":     {fmt.Errorf("resolve capture host: %w", &net.DNSError{Err: "server misbehaving", IsTemporary: true}), true},
		"dns not found":     {fmt.Errorf("resolve capture host: %w", &net.DNSError{Err: "no such host", IsNotFound: true}), false},
		"destination":       {&url.Error{Op: "Get", Err: fault.New("capture", "destination_blocked", "capture destination is not public")}, false},
		"destination dial":  {&url.Error{Op: "Get", Err: &net.OpError{Op: "dial", Net: "tcp", Err: fault.New("capture", "destination_blocked", "capture destination is not public")}}, false},
		"dns empty dial":    {&url.Error{Op: "Get", Err: &net.OpError{Op: "dial", Net: "tcp", Err: fault.New("capture", "dns_empty", "capture host has no addresses")}}, false},
		"unsupported":       {fault.New("capture", "unsupported_content", "capture requires HTML content"), false},
		"canceled":          {context.Canceled, false},
		"plain":             {errors.New("boom"), false},
		"too large wrapped": {fault.Wrap("capture.read", fault.New("capture", "response_too_large", "too large")), false},
	} {
		if got := Transient(tc.err); got != tc.want {
			t.Errorf("%s: Transient = %v, want %v", name, got, tc.want)
		}
	}
}

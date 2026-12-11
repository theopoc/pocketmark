package capture

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// The handshake must be Chrome's (GREASE first, h2 offered), not Go's, and the
// standard transport must still speak whichever protocol the server selected.
func TestChromeTLSHandshakeAndProtocol(t *testing.T) {
	for _, tc := range []struct {
		name  string
		http2 bool
		proto int
	}{{"http2", true, 2}, {"http1 only", false, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			hellos, requests := make(chan *tls.ClientHelloInfo, 1), make(chan *http.Request, 1)
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { requests <- r }))
			srv.EnableHTTP2 = tc.http2
			srv.TLS = &tls.Config{GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) { hellos <- h; return nil, nil }}
			srv.StartTLS()
			defer srv.Close()

			dial := (&net.Dialer{}).DialContext
			roots := srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
			transport := &http.Transport{DialContext: dial, DialTLSContext: chromeTLS(dial, 5*time.Second, roots), ForceAttemptHTTP2: true, DisableKeepAlives: true}
			defer transport.CloseIdleConnections()
			req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
			browserHeaders(req, true)
			resp, err := (&http.Client{Transport: transport}).Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			hello, got := <-hellos, <-requests

			if len(hello.CipherSuites) == 0 || hello.CipherSuites[0]&0x0f0f != 0x0a0a {
				t.Fatalf("handshake is not Chrome's: %+v", hello)
			}
			if !slices.Equal(hello.SupportedProtos, []string{"h2", "http/1.1"}) {
				t.Fatalf("ALPN = %v", hello.SupportedProtos)
			}
			if got.ProtoMajor != tc.proto || resp.ProtoMajor != tc.proto {
				t.Fatalf("protocol = %s, want HTTP/%d", got.Proto, tc.proto)
			}
			if got.UserAgent() != browserUserAgent || got.Header.Get("Sec-Fetch-Mode") != "navigate" {
				t.Fatalf("headers = %v", got.Header)
			}
		})
	}
}

func TestChromeTLSKeepsDialAndCertificateChecks(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	dial := (&net.Dialer{}).DialContext
	for name, tlsDial := range map[string]dialFunc{
		"untrusted certificate": chromeTLS(dial, 5*time.Second, nil),
		"private destination":   chromeTLS(publicDial(net.DefaultResolver.LookupNetIP, dial), 5*time.Second, srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs),
	} {
		transport := &http.Transport{DialTLSContext: tlsDial}
		if resp, err := (&http.Client{Transport: transport}).Get(srv.URL); err == nil {
			_ = resp.Body.Close()
			t.Errorf("%s accepted", name)
		}
		transport.CloseIdleConnections()
	}
}

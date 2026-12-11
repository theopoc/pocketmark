package capture

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"time"

	utls "github.com/refraction-networking/utls"
)

// Captures present as the Chrome release whose TLS handshake uTLS imitates:
// many sites refuse a client they cannot recognise as a browser, and a browser
// User-Agent over Go's own handshake is itself a mismatch they detect.
// shortcut: pinned to Chrome 133 on Linux, gzip only, and HTTP/2 framing stays Go's; bump with uTLS, and JavaScript challenges still need the extension.
const (
	browserUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/133.0.0.0 Safari/537.36"
	browserBrands    = `"Not(A:Brand";v="99", "Google Chrome";v="133", "Chromium";v="133"`
)

// browserHeaders sets what Chrome sends on every request; navigation adds the
// headers of a typed top-level page load. Callers keep their own Accept-Encoding.
func browserHeaders(req *http.Request, navigation bool) {
	req.Header.Set("User-Agent", browserUserAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Sec-Ch-Ua", browserBrands)
	req.Header.Set("Sec-Ch-Ua-Mobile", "?0")
	req.Header.Set("Sec-Ch-Ua-Platform", `"Linux"`)
	if !navigation {
		return
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7")
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	req.Header.Set("Sec-Fetch-Site", "none")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-User", "?1")
	req.Header.Set("Sec-Fetch-Dest", "document")
}

// chromeConn reports the negotiated protocol in the standard library's type so
// http.Transport can select HTTP/2 on a uTLS connection.
type chromeConn struct{ *utls.UConn }

func (c chromeConn) ConnectionState() tls.ConnectionState {
	s := c.UConn.ConnectionState()
	return tls.ConnectionState{
		Version:            s.Version,
		HandshakeComplete:  s.HandshakeComplete,
		CipherSuite:        s.CipherSuite,
		NegotiatedProtocol: s.NegotiatedProtocol,
		ServerName:         s.ServerName,
		PeerCertificates:   s.PeerCertificates,
		VerifiedChains:     s.VerifiedChains,
	}
}

// chromeTLS completes Chrome's TLS handshake over dial, which keeps deciding
// the destination: pass publicDial so the address checks still apply. A nil
// roots uses the system certificate pool.
func chromeTLS(dial dialFunc, timeout time.Duration, roots *x509.CertPool) dialFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		raw, err := dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		conn := utls.UClient(raw, &utls.Config{ServerName: host, RootCAs: roots}, utls.HelloChrome_133)
		if err = conn.HandshakeContext(ctx); err != nil {
			_ = raw.Close()
			return nil, err
		}
		return chromeConn{conn}, nil
	}
}

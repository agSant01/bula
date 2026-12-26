package wormhole

import (
	"context"
	"crypto/tls"
	"net/http"

	"golang.org/x/net/http2"
)

// ServeOrigin serves the live share handler as HTTP/2 on one spliced TLS
// connection so more than one request can run at once.
func ServeOrigin(ctx context.Context, conn *tls.Conn, handler http.Handler) {
	(&http2.Server{}).ServeConn(conn, &http2.ServeConnOpts{
		Context: ctx,
		Handler: handler,
		BaseConfig: &http.Server{
			Handler: handler,
		},
	})
}

// ClientTransport is an HTTP/2 round tripper on the spliced TLS connection.
func ClientTransport(conn *tls.Conn) (http.RoundTripper, error) {
	cc, err := (&http2.Transport{}).NewClientConn(conn)
	if err != nil {
		return nil, err
	}
	return roundTripper{cc}, nil
}

type roundTripper struct {
	cc *http2.ClientConn
}

func (r roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return r.cc.RoundTrip(req)
}

func (r roundTripper) CloseIdleConnections() {
	_ = r.cc.Close()
}

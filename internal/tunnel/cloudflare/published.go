package cloudflare

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	bcrypto "github.com/gsantiago/bulla/internal/crypto"
)

const (
	publishTime  = 10 * time.Second
	publishRetry = 2 * time.Second
	nameNotFound = 3 // the DNS status NXDOMAIN
)

// published reports whether a quick tunnel's name is in DNS. When Cloudflare
// limits new tunnels, some connect but never get a name. The lookup goes
// straight to Cloudflare, so that a miss is not remembered by the local network.
func published(ctx context.Context, host string) bool {
	ctx, cancel := context.WithTimeout(ctx, publishTime)
	defer cancel()
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: bcrypto.PublicClientTLSConfig()}}
	defer client.CloseIdleConnections()
	for missing := false; ; {
		status, err := lookup(ctx, client, host)
		if err == nil && status != nameNotFound {
			return true
		}
		missing = missing || err == nil
		select {
		case <-ctx.Done():
			// Without any answer this says nothing about the tunnel.
			return !missing
		case <-time.After(publishRetry):
		}
	}
}

func lookup(ctx context.Context, client *http.Client, host string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://1.1.1.1/dns-query?type=A&name="+url.QueryEscape(host), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var answer struct{ Status int }
	err = json.NewDecoder(resp.Body).Decode(&answer)
	return answer.Status, err
}

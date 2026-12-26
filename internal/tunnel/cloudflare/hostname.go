package cloudflare

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ErrHostname means the named-tunnel hostname would not get a working public
// name or certificate.
var ErrHostname = errors.New("named tunnel hostname")

const zoneLookupTime = 8 * time.Second

var routedCNAME = regexp.MustCompile(`(?i)Added CNAME (\S+)`)

// hostnameError is a named-tunnel hostname that Bula will not use as-is.
type hostnameError struct {
	host string
	live string
	zone string
	why  string
}

func (e hostnameError) Error() string {
	return e.why
}

func (e hostnameError) Unwrap() error { return ErrHostname }

// CheckHostname reports why a named-tunnel hostname will not work with
// Cloudflare's free certificate. zone is the domain from cloudflared login.
// An empty zone skips the "would become nested" check.
func CheckHostname(hostname, zone string) error {
	host, err := normalizeHostname(hostname)
	if err != nil {
		return hostnameError{host: hostname, why: err.Error()}
	}
	zone = normalizeZone(zone)
	if zone == "" {
		if labels := strings.Split(host, "."); len(labels) >= 4 {
			return hostnameError{
				host: host,
				why: fmt.Sprintf("named tunnel hostname %q is nested. Cloudflare's free certificate only covers one subdomain level (example.com and *.example.com), not names like %s",
					host, host),
			}
		}
		return nil
	}
	live := liveHostname(host, zone)
	if extraLabels(live, zone) <= 1 {
		return nil
	}
	if live != host {
		return hostnameError{
			host: host,
			live: live,
			zone: zone,
			why: fmt.Sprintf("named tunnel hostname %q is not under %s (the domain from cloudflared login), so cloudflared would create %s. That name is nested. Cloudflare's free certificate only covers one subdomain level (*.%s), not names like %s",
				host, zone, live, zone, live),
		}
	}
	return hostnameError{
		host: host,
		live: live,
		zone: zone,
		why: fmt.Sprintf("named tunnel hostname %q is nested under %s. Cloudflare's free certificate only covers one subdomain level (*.%s), not names like %s",
			host, zone, zone, host),
	}
}

func normalizeHostname(h string) (string, error) {
	h = strings.TrimSpace(h)
	h = strings.TrimPrefix(h, "https://")
	h = strings.TrimPrefix(h, "http://")
	h = strings.TrimRight(h, "/")
	h = strings.TrimSuffix(h, ".")
	h = strings.ToLower(h)
	if h == "" {
		return "", errors.New("named tunnel needs a hostname")
	}
	if strings.ContainsAny(h, " /:") || strings.Contains(h, "..") {
		return "", fmt.Errorf("named tunnel hostname %q is not a valid hostname", h)
	}
	if ip := net.ParseIP(h); ip != nil {
		return "", fmt.Errorf("named tunnel hostname %q is an IP address, not a name under your domain", h)
	}
	labels := strings.Split(h, ".")
	if len(labels) < 2 {
		return "", fmt.Errorf("named tunnel hostname %q is not a full hostname. Use one name under your domain, such as share.example.com", h)
	}
	for _, label := range labels {
		if err := hostnameLabel(label); err != nil {
			return "", fmt.Errorf("named tunnel hostname %q is not a valid hostname", h)
		}
	}
	return h, nil
}

func hostnameLabel(label string) error {
	if label == "" || len(label) > 63 {
		return errors.New("label")
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return errors.New("label")
	}
	for i := 0; i < len(label); i++ {
		c := label[i]
		if c >= 'a' && c <= 'z' {
			continue
		}
		if c >= '0' && c <= '9' {
			continue
		}
		if c == '-' {
			continue
		}
		return errors.New("label")
	}
	return nil
}

func normalizeZone(zone string) string {
	zone = strings.TrimSpace(strings.ToLower(zone))
	return strings.TrimSuffix(zone, ".")
}

func liveHostname(host, zone string) string {
	if host == zone || strings.HasSuffix(host, "."+zone) {
		return host
	}
	return host + "." + zone
}

func extraLabels(host, zone string) int {
	if host == zone {
		return 0
	}
	if !strings.HasSuffix(host, "."+zone) {
		return strings.Count(host, ".") + 1
	}
	rest := strings.TrimSuffix(host, "."+zone)
	return strings.Count(rest, ".") + 1
}

func sameHostname(a, b string) bool {
	return strings.EqualFold(strings.TrimSuffix(a, "."), strings.TrimSuffix(b, "."))
}

func routedHostname(out string) string {
	m := routedCNAME.FindStringSubmatch(out)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSuffix(m[1], ".")
}

func routedMismatch(want, out string) error {
	got := routedHostname(out)
	if got == "" || sameHostname(got, want) {
		return nil
	}
	return hostnameError{
		host: want,
		live: got,
		why: fmt.Sprintf("cloudflared created %s instead of %q. That happens when the hostname is not under the domain from cloudflared login. Cloudflare's free certificate only covers one subdomain level, so a nested name will not get a certificate",
			got, want),
	}
}

// OriginZone is the domain cloudflared login selected, from cert.pem.
func OriginZone() (string, error) {
	return originZoneName()
}

func originZoneName() (string, error) {
	return zoneFromOriginCert(originCertPath(), lookupZoneName)
}

func originCertPath() string {
	if p := strings.TrimSpace(os.Getenv("TUNNEL_ORIGIN_CERT")); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cloudflared", "cert.pem")
}

func zoneFromOriginCert(path string, lookup func(zoneID, token string) (string, error)) (string, error) {
	if path == "" {
		return "", errors.New("cloudflared origin cert was not found")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("cloudflared origin cert was not found")
	}
	zone, zoneID, token := zoneFromPEM(data)
	if zone != "" {
		return zone, nil
	}
	if zoneID == "" || token == "" || lookup == nil {
		return "", errors.New("cloudflared origin cert does not name a domain")
	}
	name, err := lookup(zoneID, token)
	if err != nil {
		return "", errors.New("could not read the domain from cloudflared login")
	}
	return name, nil
}

func zoneFromPEM(data []byte) (zone, zoneID, token string) {
	rest := data
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return zone, zoneID, token
		}
		switch block.Type {
		case "CERTIFICATE":
			if zone != "" {
				continue
			}
			cert, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				continue
			}
			zone = zoneFromDNSNames(cert.DNSNames)
		case "ARGO TUNNEL TOKEN":
			var tok struct {
				ZoneID   string `json:"zoneID"`
				APIToken string `json:"apiToken"`
			}
			if json.Unmarshal(block.Bytes, &tok) != nil {
				continue
			}
			zoneID = tok.ZoneID
			token = tok.APIToken
		}
	}
}

func zoneFromDNSNames(names []string) string {
	zone := ""
	for _, name := range names {
		name = strings.ToLower(strings.TrimSuffix(name, "."))
		name = strings.TrimPrefix(name, "*.")
		if name == "" {
			continue
		}
		if zone == "" || len(name) < len(zone) {
			zone = name
		}
	}
	return zone
}

func lookupZoneName(zoneID, token string) (string, error) {
	if zoneID == "" || token == "" {
		return "", errors.New("missing zone")
	}
	ctx, cancel := context.WithTimeout(context.Background(), zoneLookupTime)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.cloudflare.com/client/v4/zones/"+url.PathEscape(zoneID), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: zoneLookupTime}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("zone lookup status %d", resp.StatusCode)
	}
	var body struct {
		Success bool `json:"success"`
		Result  struct {
			Name string `json:"name"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	name := normalizeZone(body.Result.Name)
	if !body.Success || name == "" {
		return "", errors.New("zone lookup had no name")
	}
	return name, nil
}

package core

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hantra/internal/apperr"
	"hantra/internal/store"
)

// SiteCheck is what a visitor gets at the app's public address. A deploy can
// pass its health check on the server while the address still fails in
// front of it (a Cloudflare setting, a firewall, a missing certificate), so
// after a deploy Hantra opens the address itself and says what is wrong.
type SiteCheck struct {
	URL    string            `json:"url"`
	OK     bool              `json:"ok"`
	Note   string            `json:"note"` // why it doesn't open; "" when OK
	Params map[string]string `json:"params"`
}

// Notes worth waiting for: a first certificate takes a few seconds, and so
// does a container that just started taking traffic.
var siteRetry = map[string]bool{"cfNoCert": true, "certInvalid": true, "cfOrigin": true, "unreachable": true, "serverError": true}

// CheckSite opens the app's public address, a few times over about half a
// minute when the problem may clear by itself. It only sends GET requests.
func (c *Core) CheckSite(ctx context.Context, targetID string) (*SiteCheck, error) {
	t, err := c.DB.Target(targetID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "target")
	}
	s, err := c.DB.Server(t.ServerID)
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, err, "what", "server")
	}
	var res *SiteCheck
	for i := 0; i < 4; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return res, nil
			case <-time.After(time.Duration(3+i*3) * time.Second):
			}
		}
		res = checkSite(ctx, t, s)
		if res.OK || !siteRetry[res.Note] {
			break
		}
	}
	return res, nil
}

func checkSite(ctx context.Context, t *store.Target, s *store.Server) *SiteCheck {
	u := siteURL(t, s)
	res := &SiteCheck{URL: u, Params: map[string]string{"url": u, "domain": t.Domain}}
	if t.Domain == "" {
		res.Params["domain"] = s.Host
	}
	note, params := probeSite(ctx, u, s.ProxyPort > 0)
	res.Note, res.OK = note, note == ""
	for k, v := range params {
		res.Params[k] = v
	}
	return res
}

var siteClient = &http.Client{
	Timeout: 10 * time.Second,
	// Redirects are followed by hand, to tell a loop from a normal hop.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		TLSHandshakeTimeout: 8 * time.Second,
		DisableKeepAlives:   true,
	},
}

// probeSite reports why rawURL doesn't open, or "" when it does. shared
// means the server's own web server sits in front of kamal-proxy.
func probeSite(ctx context.Context, rawURL string, shared bool) (note string, params map[string]string) {
	params = map[string]string{}
	seen := map[string]bool{}
	cloudflare := false
	next := rawURL
	for hop := 0; hop < 8; hop++ {
		if seen[next] {
			return loopNote(cloudflare, shared), params
		}
		seen[next] = true
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, next, nil)
		if err != nil {
			return "unreachable", map[string]string{"detail": err.Error()}
		}
		req.Header.Set("User-Agent", "Hantra site check")
		resp, err := siteClient.Do(req)
		if err != nil {
			return netNote(err), map[string]string{"detail": shortErr(err)}
		}
		resp.Body.Close()
		if resp.Header.Get("Cf-Ray") != "" || strings.EqualFold(resp.Header.Get("Server"), "cloudflare") {
			cloudflare = true
		}
		code := resp.StatusCode
		params["status"] = strconv.Itoa(code)
		switch {
		case code >= 300 && code < 400 && resp.Header.Get("Location") != "":
			loc, err := resp.Location()
			if err != nil {
				return "", params
			}
			from, _ := url.Parse(next)
			if !strings.EqualFold(loc.Hostname(), from.Hostname()) {
				return "", params // sent somewhere else on purpose
			}
			next = loc.String()
			continue
		case cloudflare && (code == 525 || code == 526):
			if shared {
				return "cfNoCertShared", params
			}
			return "cfNoCert", params
		case cloudflare && code >= 520 && code <= 524:
			return "cfOrigin", params
		case code >= 500:
			return "serverError", params
		}
		return "", params
	}
	return loopNote(cloudflare, shared), params
}

func loopNote(cloudflare, shared bool) string {
	switch {
	case cloudflare && shared:
		return "cfFlexibleShared"
	case cloudflare:
		return "cfFlexible"
	}
	return "redirectLoop"
}

func netNote(err error) string {
	var unknown x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	var verify *tls.CertificateVerificationError
	if errors.As(err, &unknown) || errors.As(err, &host) || errors.As(err, &invalid) || errors.As(err, &verify) {
		return "certInvalid"
	}
	return "unreachable"
}

// shortErr keeps the end of a network error, the part that says what failed.
func shortErr(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i > 0 && i < len(s)-2 {
		s = s[i+2:]
	}
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

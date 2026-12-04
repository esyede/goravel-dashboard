package support

import (
	"net"
	"strings"
	"sync"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
)

// ClientIP is the address of the visitor (rate limits, devices, the
// activity log, Turnstile). Fiber is left to report the socket address;
// the proxy header is read here instead, because Fiber returns its raw
// value: with X-Forwarded-For, which proxies append to, the client chose
// the whole string, and a new string per request defeated every IP limit.
//
// The header (http.client_ip.header, HTTP_PROXY_HEADER) counts only when
// the socket address is a trusted proxy (http.client_ip.trusted_proxies,
// HTTP_TRUSTED_PROXIES). X-Forwarded-For is read from the right, skipping
// trusted proxies: the first other entry was written by our own proxy. A
// single-value header (X-Real-IP, CF-Connecting-IP) must hold a valid IP.
func ClientIP(ctx http.Context) string {
	socket := ctx.Request().Ip()
	header := facades.Config().GetString("http.client_ip.header")
	if header == "" {
		warnUnreadForwardedFor(ctx)
		return socket
	}

	return ResolveClientIP(socket, header, ctx.Request().Header(header), trustedProxies())
}

// ResolveClientIP applies ClientIP's rules to one request.
func ResolveClientIP(socket, header, value string, trusted []*net.IPNet) string {
	if !ipIn(socket, trusted) || strings.TrimSpace(value) == "" {
		return socket
	}

	if strings.EqualFold(header, "X-Forwarded-For") {
		entries := strings.Split(value, ",")
		for i := len(entries) - 1; i >= 0; i-- {
			ip := net.ParseIP(strings.TrimSpace(entries[i]))
			if ip == nil {
				return socket
			}
			if !ipIn(ip.String(), trusted) {
				return ip.String()
			}
		}

		return socket
	}

	if ip := net.ParseIP(strings.TrimSpace(value)); ip != nil {
		return ip.String()
	}

	return socket
}

// ParseTrustedProxies reads IPs and CIDRs; invalid entries are skipped.
func ParseTrustedProxies(entries []string) []*net.IPNet {
	var nets []*net.IPNet
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if !strings.Contains(entry, "/") {
			if ip := net.ParseIP(entry); ip != nil {
				entry = ip.String() + "/128"
				if ip.To4() != nil {
					entry = ip.String() + "/32"
				}
			}
		}
		if _, network, err := net.ParseCIDR(entry); err == nil {
			nets = append(nets, network)
		}
	}

	return nets
}

var (
	trustedOnce sync.Once
	trusted     []*net.IPNet
)

func trustedProxies() []*net.IPNet {
	trustedOnce.Do(func() {
		entries, _ := facades.Config().Get("http.client_ip.trusted_proxies").([]string)
		trusted = ParseTrustedProxies(entries)
	})

	return trusted
}

func ipIn(raw string, nets []*net.IPNet) bool {
	ip := net.ParseIP(raw)
	if ip == nil {
		return false
	}
	for _, network := range nets {
		if network.Contains(ip) {
			return true
		}
	}

	return false
}

var forwardedOnce sync.Once

// warnUnreadForwardedFor notes once that requests arrive through a proxy
// while no header is configured: every visitor then shares the proxy's
// address, and so its rate-limit buckets.
func warnUnreadForwardedFor(ctx http.Context) {
	if ctx.Request().Header("X-Forwarded-For") == "" {
		return
	}
	forwardedOnce.Do(func() {
		facades.Log().Warning("client ip: requests carry X-Forwarded-For but HTTP_PROXY_HEADER/HTTP_TRUSTED_PROXIES are unset: " +
			"every visitor counts as the proxy's address (" + ctx.Request().Ip() + ") for rate limits and the activity log")
	})
}

package services

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
)

// DNS lookups of the MX check; tests replace them.
var (
	LookupMX   = net.DefaultResolver.LookupMX
	LookupHost = net.DefaultResolver.LookupHost
)

// mxLookupTimeout bounds one domain's lookups: a slow resolver delays the
// login by at most this much, then the address is let through.
const mxLookupTimeout = 3 * time.Second

// How long an answer is kept: a domain is checked once in a while, not on
// every login.
const (
	mxAcceptTTL = 6 * time.Hour
	mxRejectTTL = 30 * time.Minute
)

// EmailDomainAcceptsMail reports whether the address's domain can receive
// mail (login.check_mx): it has MX records, or, lacking them, an address
// record (RFC 5321 §5.1). A domain that does not exist or publishes a null
// MX (RFC 7505) cannot, so no mail is sent there to bounce. A lookup that
// fails for any other reason (timeout, resolver down) lets the address
// through: a DNS problem must not stop people logging in.
func EmailDomainAcceptsMail(ctx http.Context, email string) bool {
	if !LoginBotChecks() || !NewSettingsService().Bool(ctx, "login.check_mx") {
		return true
	}
	_, domain, ok := strings.Cut(email, "@")
	domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	if !ok || domain == "" {
		return false
	}

	if localDemoDomain(domain) {
		return true
	}

	key := "mx:" + domain
	switch facades.Cache().GetString(key) {
	case "1":
		return true
	case "0":
		return false
	}

	accepts, known := lookupMailDomain(domain)
	if !known {
		return true
	}
	ttl := mxAcceptTTL
	if !accepts {
		ttl = mxRejectTTL
		facades.Log().Info(fmt.Sprintf("login: %s does not accept mail, no link sent", domain))
	}
	value := "0"
	if accepts {
		value = "1"
	}
	_ = facades.Cache().Put(key, value, ttl)

	return accepts
}

// localDemoDomain: on a local machine the demo accounts use reserved
// test TLDs (RFC 2606, demo@saas.test), which never have MX records.
// Elsewhere they are checked like any domain, and refused.
func localDemoDomain(domain string) bool {
	if facades.Config().GetString("app.env") != "local" {
		return false
	}
	for _, tld := range []string{".test", ".example", ".localhost"} {
		if strings.HasSuffix(domain, tld) {
			return true
		}
	}

	return false
}

// lookupMailDomain answers whether domain takes mail; known is false when
// DNS gave no definite answer.
func lookupMailDomain(domain string) (accepts, known bool) {
	ctx, cancel := context.WithTimeout(context.Background(), mxLookupTimeout)
	defer cancel()

	records, err := LookupMX(ctx, domain)
	if err == nil && len(records) > 0 {
		// A null MX: one record, host ".", says the domain takes no mail.
		if len(records) == 1 && strings.TrimSuffix(records[0].Host, ".") == "" {
			return false, true
		}
		return true, true
	}
	if err != nil && !isNotFound(err) {
		return false, false
	}

	// No MX: mail goes to the domain's own address, if it has one.
	hosts, err := LookupHost(ctx, domain)
	if err == nil && len(hosts) > 0 {
		return true, true
	}
	if err == nil || isNotFound(err) {
		return false, true
	}

	return false, false
}

func isNotFound(err error) bool {
	var dnsErr *net.DNSError

	return errors.As(err, &dnsErr) && dnsErr.IsNotFound
}

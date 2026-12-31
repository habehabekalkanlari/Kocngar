// Package outbound applies destination policy to origin and webhook connections.
package outbound

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var errDestination = errors.New("outbound destination denied")

// ValidateOrigin checks a configured HTTP(S) base URL without requiring DNS
// to be available at startup. Use Transport(false) to check resolved addresses.
func ValidateOrigin(u *url.URL) error {
	if u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Opaque != "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return errors.New("expected HTTP(S) origin without credentials, query or fragment")
	}
	host := u.Hostname()
	if host == "" || strings.ContainsAny(host, " \t\r\n/@\\?#%[]") || strings.HasSuffix(u.Host, ":") {
		return errors.New("invalid origin host")
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return errors.New("invalid origin port")
		}
	}
	ip, err := netip.ParseAddr(host)
	if strings.HasPrefix(u.Host, "[") != ip.Is6() || (err != nil && strings.Contains(host, ":")) {
		return errors.New("invalid origin address")
	}
	if err == nil && !allowed(ip, false) {
		return errDestination
	}
	return nil
}

// Transport returns a direct transport that checks each DNS result before
// dialing its numeric address. Some platforms rewrite unspecified addresses
// to loopback before a Dialer.ControlContext hook can inspect them.
func Transport(webhook bool) *http.Transport {
	d := &net.Dialer{KeepAlive: 30 * time.Second}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		lastErr := errDestination
		for i, ip := range ips {
			if !allowed(ip, webhook) || webhook && ip.Unmap().IsLoopback() && !explicitLoopback(host) {
				continue
			}
			// Leave time for fallback if the first address is unreachable.
			deadline, _ := ctx.Deadline()
			budget := max(2*time.Second, time.Until(deadline)/time.Duration(len(ips)-i))
			attempt, stop := context.WithTimeout(ctx, budget)
			conn, err := d.DialContext(attempt, network, net.JoinHostPort(ip.Unmap().String(), port))
			stop()
			if err == nil {
				return conn, nil
			}
			lastErr = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		}
		return nil, lastErr
	}
	return &http.Transport{
		DialContext:           dial,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

func explicitLoopback(host string) bool {
	ip, _ := netip.ParseAddr(host)
	return ip.Unmap().IsLoopback() || strings.EqualFold(host, "localhost")
}

// Cloud infrastructure endpoints outside the link-local ranges.
var metadata = map[netip.Addr]bool{
	netip.MustParseAddr("100.100.100.200"): true,
	netip.MustParseAddr("168.63.129.16"):   true,
	netip.MustParseAddr("fd00:ec2::254"):   true,
	netip.MustParseAddr("fd20:ce::254"):    true,
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// IsGlobalUnicast includes special-use networks that are not public.
var nonPublic = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func allowed(ip netip.Addr, webhook bool) bool {
	ip = ip.Unmap().WithZone("")
	if ip.IsLoopback() {
		return true
	}
	if !ip.IsGlobalUnicast() || metadata[ip] || (ip.Is4() && ip.As4()[0] == 0) {
		return false
	}
	if nat64.Contains(ip) {
		b := ip.As16()
		return !webhook && allowed(netip.AddrFrom4([4]byte(b[12:])), false)
	}
	if !webhook {
		return true
	}
	if ip.IsPrivate() || (ip.Is6() && !globalIPv6.Contains(ip)) {
		return false
	}
	for _, prefix := range nonPublic {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

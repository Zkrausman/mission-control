package main

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
)

const maxProxyAuthorities = 5

type proxyAuthorityFlags []string

func (a *proxyAuthorityFlags) String() string { return strings.Join(*a, ",") }
func (a *proxyAuthorityFlags) Set(value string) error {
	if len(*a) >= maxProxyAuthorities {
		return fmt.Errorf("at most %d proxy authorities may be supplied", maxProxyAuthorities)
	}
	if !validProxyAuthority(value) {
		return fmt.Errorf("proxy authority must be an exact lowercase DNS hostname and explicit numeric port")
	}
	for _, previous := range *a {
		if previous == value {
			return fmt.Errorf("duplicate proxy authority")
		}
	}
	*a = append(*a, value)
	return nil
}

// validPort accepts only canonical decimal port numbers in the TCP range.
func validPort(port string) bool {
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535 && strconv.Itoa(n) == port
}

// The explicit proxy authority is a fully qualified ASCII DNS name with an
// explicit canonical port. No suffix matching, DNS resolution or wildcards.
func validProxyAuthority(authority string) bool {
	host, port, err := net.SplitHostPort(authority)
	if err != nil || !validPort(port) || net.ParseIP(host) != nil || len(host) > 253 || !strings.Contains(host, ".") || authority != host+":"+port {
		return false
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	// Reject numeric-only final labels, including noncanonical IP-like names.
	last := labels[len(labels)-1]
	return strings.ContainsAny(last, "abcdefghijklmnopqrstuvwxyz")
}

func isLoopbackAuthority(authority string) bool {
	if authority == "" {
		return false
	}
	if host, port, err := net.SplitHostPort(authority); err == nil {
		if !validPort(port) {
			return false
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return false
		}
		// Host + port requires brackets only for IPv6 literals.
		if strings.Contains(host, ":") {
			return authority == "["+host+"]:"+port
		}
		return authority == host+":"+port
	}
	if strings.HasPrefix(authority, "[") && strings.HasSuffix(authority, "]") {
		host := authority[1 : len(authority)-1]
		ip := net.ParseIP(host)
		return strings.Contains(host, ":") && ip != nil && ip.IsLoopback()
	}
	ip := net.ParseIP(authority)
	return !strings.Contains(authority, ":") && ip != nil && ip.IsLoopback()
}

func loopbackHostOnly(next http.Handler) http.Handler { return allowedHTTPAuthority(next, nil) }

// A configured authority admits requests only from a local TCP peer. It is
// not authentication; the operator's trusted reverse proxy enforces access.
// The sole request authority is r.Host. Forwarded headers are not consulted.
func allowedHTTPAuthority(next http.Handler, authorities []string) http.Handler {
	allowed := make(map[string]struct{}, len(authorities))
	for _, a := range authorities {
		if validProxyAuthority(a) {
			allowed[a] = struct{}{}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isLoopbackAuthority(r.Host) {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := allowed[r.Host]; ok {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err == nil {
				if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
					next.ServeHTTP(w, r)
					return
				}
			}
		}
		http.Error(w, "request authority not allowed", http.StatusForbidden)
	})
}

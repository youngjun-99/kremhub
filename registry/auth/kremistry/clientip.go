package kremistry

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"sync"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/legacyenv"
)

// EnvTrustedProxies lists the reverse proxies (comma-separated IPs or CIDRs)
// whose X-Forwarded-For header is believed when an address grants access.
const EnvTrustedProxies = "KREMISTRY_TRUSTED_PROXIES"

var trustedProxies = sync.OnceValues(func() ([]netip.Prefix, error) {
	return parseTrustedProxies(legacyenv.Getenv(EnvTrustedProxies))
})

func parseTrustedProxies(value string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range strings.Split(value, ",") {
		if strings.TrimSpace(item) == "" {
			continue
		}
		prefix, err := store.ParseIPOrCIDR(item)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", EnvTrustedProxies, err)
		}
		// Trusting every peer would let any client forge its address.
		if prefix.Bits() == 0 {
			return nil, fmt.Errorf("%s: a /0 network would trust every client", EnvTrustedProxies)
		}
		out = append(out, prefix)
	}
	return out, nil
}

// ClientIP returns an address that is safe to base access decisions on. It
// differs from the address in the activity log, which takes the first
// X-Forwarded-For entry and can therefore be forged by the client.
func ClientIP(r *http.Request) (netip.Addr, error) {
	proxies, err := trustedProxies()
	if err != nil {
		return netip.Addr{}, err
	}
	return resolveClientIP(r, proxies)
}

// resolveClientIP walks X-Forwarded-For from the nearest hop outwards and
// returns the first address that is not a trusted proxy. It fails closed: a
// forwarded request from an unlisted proxy has no usable address, so
// allowlisting the proxy's own address cannot open the registry to everyone
// behind it.
func resolveClientIP(r *http.Request, proxies []netip.Prefix) (netip.Addr, error) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("unusable peer address: %w", err)
	}
	addr := peer.Addr().Unmap().WithZone("")

	if !containsAddr(proxies, addr) {
		for _, header := range []string{"X-Forwarded-For", "X-Real-Ip", "Forwarded"} {
			if len(r.Header.Values(header)) > 0 {
				return netip.Addr{}, fmt.Errorf("request was forwarded by %s, which is not in %s", addr, EnvTrustedProxies)
			}
		}
		return addr, nil
	}

	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return netip.Addr{}, fmt.Errorf("trusted proxy %s sent no usable X-Forwarded-For", addr)
		}
		hop = hop.Unmap().WithZone("")
		if !containsAddr(proxies, hop) {
			return hop, nil
		}
	}
	return netip.Addr{}, errors.New("X-Forwarded-For names only trusted proxies")
}

func containsAddr(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

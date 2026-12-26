package store

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrTrustedIPExists is returned when the same network is registered twice.
var ErrTrustedIPExists = errors.New("this address is already registered")

// TrustedPushIP is a network whose clients may push without a credential.
type TrustedPushIP struct {
	ID          string    `json:"id"`
	CIDR        string    `json:"cidr"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ParseIPOrCIDR parses a single address or a CIDR into its canonical network.
func ParseIPOrCIDR(value string) (netip.Prefix, error) {
	value = strings.TrimSpace(value)
	if addr, err := netip.ParseAddr(value); err == nil {
		if addr.Zone() != "" {
			return netip.Prefix{}, errors.New("IPv6 zones are not supported")
		}
		addr = addr.Unmap()
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}
	prefix, err := netip.ParsePrefix(value)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("%q is not an IP address or CIDR", value)
	}
	if prefix.Addr().Is4In6() {
		return netip.Prefix{}, errors.New("write IPv4 networks in IPv4 form")
	}
	return prefix.Masked(), nil
}

// NormalizeTrustedCIDR validates and canonicalizes a trusted push network.
// A /0 would drop authentication for everyone, so it is refused.
func NormalizeTrustedCIDR(value string) (string, error) {
	prefix, err := ParseIPOrCIDR(value)
	if err != nil {
		return "", err
	}
	if prefix.Bits() == 0 {
		return "", errors.New("a /0 network would allow every address")
	}
	return prefix.String(), nil
}

// CreateTrustedPushIP stores entry with its CIDR canonicalized.
func (s *Store) CreateTrustedPushIP(ctx context.Context, entry *TrustedPushIP) error {
	cidr, err := NormalizeTrustedCIDR(entry.CIDR)
	if err != nil {
		return err
	}
	entry.CIDR = cidr
	existing, err := s.ListTrustedPushIPs(ctx)
	if err != nil {
		return err
	}
	for _, other := range existing {
		if other.CIDR == cidr {
			return ErrTrustedIPExists
		}
	}
	entry.ID = uuid.NewString()
	entry.CreatedAt = utcNow()
	entry.UpdatedAt = entry.CreatedAt
	_, err = s.exec(ctx, `INSERT INTO trusted_push_ip (id, cidr, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		entry.ID, entry.CIDR, entry.Description, entry.CreatedAt, entry.UpdatedAt)
	return err
}

// DeleteTrustedPushIP removes an entry and returns the network it covered.
func (s *Store) DeleteTrustedPushIP(ctx context.Context, id string) (string, error) {
	entries, err := s.ListTrustedPushIPs(ctx)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.ID != id {
			continue
		}
		res, err := s.exec(ctx, `DELETE FROM trusted_push_ip WHERE id = ?`, id)
		if err != nil {
			return "", err
		}
		return entry.CIDR, requireRowAffected(res)
	}
	return "", ErrNotFound
}

// ListTrustedPushIPs returns every entry, newest first.
func (s *Store) ListTrustedPushIPs(ctx context.Context) ([]*TrustedPushIP, error) {
	rows, err := s.query(ctx, `SELECT id, cidr, description, created_at, updated_at FROM trusted_push_ip ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*TrustedPushIP{}
	for rows.Next() {
		var entry TrustedPushIP
		var created, updated timestamp
		if err := rows.Scan(&entry.ID, &entry.CIDR, &entry.Description, &created, &updated); err != nil {
			return nil, err
		}
		entry.CreatedAt, entry.UpdatedAt = created.Time(), updated.Time()
		out = append(out, &entry)
	}
	return out, rows.Err()
}

// IsTrustedPushIP reports whether addr may push without a credential.
func (s *Store) IsTrustedPushIP(ctx context.Context, addr netip.Addr) (bool, error) {
	entries, err := s.ListTrustedPushIPs(ctx)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		prefix, err := netip.ParsePrefix(entry.CIDR)
		if err != nil {
			return false, fmt.Errorf("stored trusted push network: %w", err)
		}
		if prefix.Contains(addr) {
			return true, nil
		}
	}
	return false, nil
}

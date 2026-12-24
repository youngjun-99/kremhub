package store

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func TestNormalizeTrustedCIDR(t *testing.T) {
	for in, want := range map[string]string{
		" 203.0.113.10 ":      "203.0.113.10/32",
		"10.0.0.7/24":         "10.0.0.0/24",
		"::ffff:203.0.113.10": "203.0.113.10/32",
		"2001:db8::1":         "2001:db8::1/128",
		"0.0.0.0/0":           "",
		"::/0":                "",
		"::ffff:0.0.0.0/96":   "",
		"fe80::1%eth0":        "",
		"example.com":         "",
		"":                    "",
	} {
		got, err := NormalizeTrustedCIDR(in)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("NormalizeTrustedCIDR(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestTrustedPushIPLifecycle(t *testing.T) {
	s, ctx := testStore(t), context.Background()
	entry := &TrustedPushIP{CIDR: "10.0.0.7/24", Description: "build"}
	if err := s.CreateTrustedPushIP(ctx, entry); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTrustedPushIP(ctx, &TrustedPushIP{CIDR: "10.0.0.0/24"}); !errors.Is(err, ErrTrustedIPExists) {
		t.Fatalf("duplicate err = %v", err)
	}
	for addr, want := range map[string]bool{"10.0.0.200": true, "10.0.1.1": false, "2001:db8::1": false} {
		got, err := s.IsTrustedPushIP(ctx, netip.MustParseAddr(addr))
		if err != nil || got != want {
			t.Errorf("IsTrustedPushIP(%s) = %t, %v; want %t", addr, got, err, want)
		}
	}
	if cidr, err := s.DeleteTrustedPushIP(ctx, entry.ID); err != nil || cidr != "10.0.0.0/24" {
		t.Fatalf("delete = %q, %v", cidr, err)
	}
	if _, err := s.DeleteTrustedPushIP(ctx, entry.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete err = %v", err)
	}
}

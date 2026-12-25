package kremistry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/registry/auth"
)

func requestFrom(remote string, forwarded ...string) *http.Request {
	r := httptest.NewRequest(http.MethodPut, "/v2/org/app/manifests/v1", nil)
	r.RemoteAddr = remote
	for _, value := range forwarded {
		r.Header.Add("X-Forwarded-For", value)
	}
	return r
}

func TestResolveClientIP(t *testing.T) {
	proxies, err := parseTrustedProxies("172.18.0.5, 10.9.0.0/24")
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		req  *http.Request
		want string // "" means no usable address
	}{
		"direct":                    {requestFrom("203.0.113.10:4000"), "203.0.113.10"},
		"direct v4-mapped":          {requestFrom("[::ffff:203.0.113.10]:4000"), "203.0.113.10"},
		"direct v6":                 {requestFrom("[2001:db8::1]:4000"), "2001:db8::1"},
		"direct with forged header": {requestFrom("198.51.100.1:4000", "203.0.113.10"), ""},
		"trusted proxy":             {requestFrom("172.18.0.5:4000", "203.0.113.10"), "203.0.113.10"},
		"forged entry is ignored":   {requestFrom("172.18.0.5:4000", "203.0.113.10, 198.51.100.1"), "198.51.100.1"},
		"forged separate header":    {requestFrom("172.18.0.5:4000", "203.0.113.10", "198.51.100.1"), "198.51.100.1"},
		"proxy chain":               {requestFrom("172.18.0.5:4000", "203.0.113.10, 10.9.0.7"), "203.0.113.10"},
		"proxy without header":      {requestFrom("172.18.0.5:4000"), ""},
		"proxy with garbage":        {requestFrom("172.18.0.5:4000", "203.0.113.10, unknown"), ""},
		"only proxies":              {requestFrom("172.18.0.5:4000", "10.9.0.7"), ""},
	} {
		t.Run(name, func(t *testing.T) {
			addr, err := resolveClientIP(tc.req, proxies)
			if tc.want == "" {
				if err == nil {
					t.Fatalf("resolved %s, want error", addr)
				}
				return
			}
			if err != nil || addr.String() != tc.want {
				t.Fatalf("got %s, %v; want %s", addr, err, tc.want)
			}
		})
	}
	for _, bad := range []string{"0.0.0.0/0", "::/0", "proxy.local"} {
		if _, err := parseTrustedProxies(bad); err == nil {
			t.Errorf("trusted proxies %q accepted", bad)
		}
	}
}

func TestTrustedIPPushesWithoutCredentials(t *testing.T) {
	ac, s := testController(t)
	var err error
	if ac.proxies, err = parseTrustedProxies("172.18.0.5"); err != nil {
		t.Fatal(err)
	}
	const trusted, outsider = "203.0.113.10:4000", "198.51.100.1:4000"
	push := []auth.Access{pullAccess("org/app"), pushAccess("org/app")}

	if _, err := ac.Authorized(requestFrom(trusted), push...); err == nil {
		t.Fatal("push allowed before the address was registered")
	}
	entry := &store.TrustedPushIP{CIDR: "203.0.113.10"}
	if err := s.CreateTrustedPushIP(context.Background(), entry); err != nil {
		t.Fatal(err)
	}
	// Registering the proxy itself must not open the registry to its clients.
	if err := s.CreateTrustedPushIP(context.Background(), &store.TrustedPushIP{CIDR: "172.18.0.9"}); err != nil {
		t.Fatal(err)
	}

	grant, err := ac.Authorized(requestFrom(trusted), push...)
	if err != nil {
		t.Fatalf("trusted push denied: %v", err)
	}
	if grant.User.Name != "ip:203.0.113.10" {
		t.Fatalf("grant user = %q", grant.User.Name)
	}
	if _, err := ac.Authorized(requestFrom(trusted)); err != nil {
		t.Fatalf("/v2/ probe challenged, docker would demand a login: %v", err)
	}
	if _, err := ac.Authorized(requestFrom("172.18.0.5:4000", "203.0.113.10"), push...); err != nil {
		t.Fatalf("trusted push through proxy denied: %v", err)
	}

	catalog := auth.Access{Resource: auth.Resource{Type: "registry", Name: "catalog"}, Action: "*"}
	withBadPassword := requestFrom(trusted)
	withBadPassword.SetBasicAuth("ci", "wrong")
	withBearer := requestFrom(trusted)
	withBearer.Header.Set("Authorization", "Bearer x")
	for name, tc := range map[string]struct {
		req    *http.Request
		access []auth.Access
	}{
		"delete":            {requestFrom(trusted), []auth.Access{deleteAccess("org/app")}},
		"catalog":           {requestFrom(trusted), []auth.Access{catalog}},
		"other address":     {requestFrom(outsider), push},
		"other probe":       {requestFrom(outsider), nil},
		"forged header":     {requestFrom(outsider, "203.0.113.10"), push},
		"forged via proxy":  {requestFrom("172.18.0.5:4000", "203.0.113.10, 198.51.100.1"), push},
		"unlisted proxy":    {requestFrom("172.18.0.9:4000", "198.51.100.1"), push},
		"wrong password":    {withBadPassword, push},
		"other auth scheme": {withBearer, push},
	} {
		if _, err := ac.Authorized(tc.req, tc.access...); err == nil {
			t.Errorf("%s: authorized", name)
		} else if _, ok := err.(auth.Challenge); !ok {
			t.Errorf("%s: want challenge, got %v", name, err)
		}
	}

	if _, err := s.DeleteTrustedPushIP(context.Background(), entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := ac.Authorized(requestFrom(trusted), push...); err == nil {
		t.Fatal("push allowed after the address was removed")
	}
}

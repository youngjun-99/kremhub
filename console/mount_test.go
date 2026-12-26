package console

import (
	"testing"

	"github.com/distribution/distribution/v3/configuration"
	"github.com/distribution/distribution/v3/console/quota"
)

func TestEnableQuotaMiddlewareAppendsOnceAndPreservesConfiguration(t *testing.T) {
	config := &configuration.Configuration{
		Middleware: map[string][]configuration.Middleware{
			"repository": {{Name: "existing", Options: map[string]any{"enabled": true}}},
		},
	}
	enableQuotaMiddleware(config)
	enableQuotaMiddleware(config)
	got := config.Middleware["repository"]
	if len(got) != 2 || got[0].Name != "existing" || got[1].Name != quota.MiddlewareName {
		t.Fatalf("repository middleware=%+v", got)
	}
}

func TestEnableQuotaMiddlewareInitializesEmptyConfiguration(t *testing.T) {
	config := &configuration.Configuration{}
	enableQuotaMiddleware(config)
	got := config.Middleware["repository"]
	if len(got) != 1 || got[0].Name != quota.MiddlewareName {
		t.Fatalf("repository middleware=%+v", got)
	}
}

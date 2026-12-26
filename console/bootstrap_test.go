package console

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/distribution/distribution/v3/console/store"
)

func TestBootstrapCreatesOnlyInitialAdmin(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open(ctx, store.SQLite, filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	t.Setenv(EnvAdminUser, "bootstrap-admin")
	t.Setenv(EnvAdminPassword, "Example!Password42")

	if err := bootstrapAdmin(ctx, s); err != nil {
		t.Fatal(err)
	}
	u, err := s.GetUserByUsername(ctx, "bootstrap-admin")
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != store.RoleAdmin {
		t.Fatalf("bootstrap role=%q, want admin", u.Role)
	}
	if err := bootstrapAdmin(ctx, s); err != nil {
		t.Fatal(err)
	}
	if count, err := s.CountUsers(ctx); err != nil || count != 1 {
		t.Fatalf("bootstrap user count=%d err=%v", count, err)
	}
}

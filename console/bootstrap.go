package console

import (
	"context"

	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/console/store"
	"github.com/distribution/distribution/v3/internal/legacyenv"
)

const (
	// EnvAdminUser / EnvAdminPassword seed the first console account when the
	// console_user table is empty. Ignored afterwards.
	EnvAdminUser     = "KREMISTRY_ADMIN_USER"
	EnvAdminPassword = "KREMISTRY_ADMIN_PASSWORD"
)

// bootstrapAdmin creates the initial console account on an empty database.
// Without KREMISTRY_ADMIN_PASSWORD the account is admin/admin with
// must_change_password set — the UI forces a password change right after the
// first login.
func bootstrapAdmin(ctx context.Context, s *store.Store) error {
	n, err := s.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}

	username := legacyenv.Getenv(EnvAdminUser)
	if username == "" {
		username = "admin"
	}

	password := legacyenv.Getenv(EnvAdminPassword)
	defaulted := password == ""
	if defaulted {
		password = "admin"
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := s.CreateUser(ctx, &store.ConsoleUser{
		Username:           username,
		DisplayName:        "Administrator",
		Role:               store.RoleAdmin,
		PasswordHash:       string(hash),
		MustChangePassword: defaulted,
	}); err != nil {
		return err
	}

	if defaulted {
		logrus.Warnf("kremistry console: created initial account %s/admin — "+
			"the console will require a password change on first login", username)
	} else {
		logrus.Infof("kremistry console: created initial account %q", username)
	}
	return nil
}

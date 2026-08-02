package console

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"os"

	"github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"

	"github.com/distribution/distribution/v3/console/store"
)

const (
	// EnvAdminUser / EnvAdminPassword seed the first console account when the
	// console_user table is empty. Ignored afterwards.
	EnvAdminUser     = "DOTGAN_ADMIN_USER"
	EnvAdminPassword = "DOTGAN_ADMIN_PASSWORD"
)

// bootstrapAdmin creates the initial console account on an empty database.
// With no DOTGAN_ADMIN_PASSWORD a temporary password is generated and printed
// to the log exactly once, with must_change_password set.
func bootstrapAdmin(ctx context.Context, s *store.Store) error {
	n, err := s.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}

	username := os.Getenv(EnvAdminUser)
	if username == "" {
		username = "admin"
	}

	password := os.Getenv(EnvAdminPassword)
	generated := password == ""
	if generated {
		var b [12]byte
		if _, err := rand.Read(b[:]); err != nil {
			return err
		}
		password = base64.RawURLEncoding.EncodeToString(b[:])
	}
	// No length check here: the env value is the operator's deliberate choice
	// (e.g. admin/admin on a LAN-only console). The 8-char minimum still
	// applies to accounts created or changed through the console API.

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := s.CreateUser(ctx, &store.ConsoleUser{
		Username:           username,
		DisplayName:        "Administrator",
		PasswordHash:       string(hash),
		MustChangePassword: generated,
	}); err != nil {
		return err
	}

	if generated {
		logrus.Warnf("dotgan console: created initial admin %q with temporary password %q — "+
			"log in and change it now (shown only once)", username, password)
	} else {
		logrus.Infof("dotgan console: created initial admin %q", username)
	}
	return nil
}

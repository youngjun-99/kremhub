package api

import (
	"net/http"

	"github.com/distribution/distribution/v3/console/store"
)

type routeSpec struct {
	Pattern string
	Public  bool
	Roles   []store.Role
}

func allOperators() []store.Role {
	return []store.Role{store.RoleAdmin, store.RoleDeveloper}
}

func developers() []store.Role {
	return []store.Role{store.RoleAdmin, store.RoleDeveloper}
}

func admins() []store.Role { return []store.Role{store.RoleAdmin} }

func roleAllowed(role store.Role, allowed []store.Role) bool {
	for _, candidate := range allowed {
		if role == candidate {
			return true
		}
	}
	return false
}

// authorize is the single console authentication and authorization
// chokepoint. A route without an explicit role list is denied by default.
func (h *Handler) authorize(spec routeSpec, next http.HandlerFunc) http.HandlerFunc {
	if spec.Public {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(CookieName)
		if err != nil || cookie.Value == "" {
			writeError(w, http.StatusUnauthorized, "not logged in")
			return
		}
		p, err := h.sessions.Verify(r.Context(), cookie.Value)
		if err != nil {
			clearSessionCookie(w, r)
			writeError(w, http.StatusUnauthorized, "session expired")
			return
		}
		if !roleAllowed(p.User.Role, spec.Roles) {
			writeError(w, http.StatusForbidden, "forbidden for role "+string(p.User.Role))
			return
		}
		next(w, r.WithContext(contextWithPrincipal(r.Context(), p)))
	}
}

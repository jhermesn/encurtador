package server

import (
	"log/slog"
	"net/http"

	"github.com/coreos/go-oidc/v3/oidc"
)

const accessTokenHeader = "Cf-Access-Jwt-Assertion" // #nosec G101 -- a header name

// RequireAccess accepts only requests that carry a token signed by Cloudflare
// Access for this application. Access already asks for the login at the edge; this
// check stops requests that reach the admin port by any other path.
func RequireAccess(verifier *oidc.IDTokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := verifier.Verify(r.Context(), r.Header.Get(accessTokenHeader)); err != nil {
				slog.Warn("admin request rejected", "error", err)
				writeProblem(w, http.StatusUnauthorized, "unauthenticated", "a valid Cloudflare Access login is required")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

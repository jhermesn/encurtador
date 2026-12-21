package server

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/jhermesn/encurtador/internal/links"
)

const (
	target   = "https://example.com/page"
	issuer   = "https://team.cloudflareaccess.com"
	audience = "app-audience"
	proxyIP  = "X-Client-IP"
)

var ui = fstest.MapFS{"index.html": {Data: []byte("<title>UI</title>")}}

func noAuth(next http.Handler) http.Handler { return next }

func newStore(t *testing.T, existing ...links.NewLink) *links.Store {
	t.Helper()
	store, err := links.Open(filepath.Join(t.TempDir(), "links.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range existing {
		if _, err := store.Create(link); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func do(handler http.Handler, method, path, body string, headers map[string]string) *http.Response {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Result()
}

func submitPassword(handler http.Handler, slug, password, clientIP string) *http.Response {
	form := url.Values{"password": {password}}.Encode()
	return do(handler, http.MethodPost, "/"+slug, form, map[string]string{
		"Content-Type": "application/x-www-form-urlencoded", proxyIP: clientIP,
	})
}

func TestPublic_OpenLink_RedirectsWithoutCaching(t *testing.T) {
	handler := NewPublic(newStore(t, links.NewLink{Slug: "docs", TargetURL: target}), "")

	response := do(handler, http.MethodGet, "/docs", "", nil)

	if response.StatusCode != http.StatusFound || response.Header.Get("Location") != target {
		t.Errorf("got %d to %q", response.StatusCode, response.Header.Get("Location"))
	}
	if cache := response.Header.Get("Cache-Control"); cache != "no-store" {
		t.Errorf("Cache-Control = %q", cache)
	}
}

func TestPublic_ProtectedLink_RevealsTargetOnlyWithPassword(t *testing.T) {
	handler := NewPublic(newStore(t, links.NewLink{Slug: "locked", TargetURL: target, Password: "right"}), proxyIP)

	gate := do(handler, http.MethodGet, "/locked", "", nil)
	denied := submitPassword(handler, "locked", "wrong", "192.0.2.1")
	allowed := submitPassword(handler, "locked", "right", "192.0.2.1")

	if gate.StatusCode != http.StatusOK || gate.Header.Get("Location") != "" {
		t.Errorf("gate: %d, Location %q", gate.StatusCode, gate.Header.Get("Location"))
	}
	if denied.StatusCode != http.StatusUnauthorized || denied.Header.Get("Location") != "" {
		t.Errorf("wrong password: %d, Location %q", denied.StatusCode, denied.Header.Get("Location"))
	}
	if allowed.StatusCode != http.StatusSeeOther || allowed.Header.Get("Location") != target {
		t.Errorf("right password: %d, Location %q", allowed.StatusCode, allowed.Header.Get("Location"))
	}
}

func TestPublic_PasswordGuessing_IsLimitedPerVisitor(t *testing.T) {
	handler := NewPublic(newStore(t, links.NewLink{Slug: "locked", TargetURL: target, Password: "right"}), proxyIP)
	for range unlocksPerMinute {
		submitPassword(handler, "locked", "wrong", "192.0.2.1")
	}

	blocked := submitPassword(handler, "locked", "right", "192.0.2.1")
	other := submitPassword(handler, "locked", "right", "192.0.2.2")

	if blocked.StatusCode != http.StatusTooManyRequests {
		t.Errorf("same visitor: %d, want 429", blocked.StatusCode)
	}
	if other.StatusCode != http.StatusSeeOther {
		t.Errorf("other visitor: %d, want 303", other.StatusCode)
	}
}

func TestPublic_AdminRoutes_DoNotExist(t *testing.T) {
	store := newStore(t, links.NewLink{Slug: "docs", TargetURL: target})
	handler := NewPublic(store, "")

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/links"},
		{http.MethodPost, "/api/links"},
		{http.MethodDelete, "/api/links/docs"},
		{http.MethodGet, "/"},
	} {
		response := do(handler, route.method, route.path, `{"target_url":"`+target+`"}`, nil)
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s: %d, want 404", route.method, route.path, response.StatusCode)
		}
	}
	if total := len(store.List()); total != 1 {
		t.Errorf("links = %d, want 1", total)
	}
}

func TestAdmin_CreateListDelete(t *testing.T) {
	handler := NewAdmin(newStore(t), "https://go.example.com", ui, noAuth)

	created := do(handler, http.MethodPost, "/api/links", `{"slug":"docs","target_url":"`+target+`","password":"x"}`, nil)
	var link linkResponse
	if err := json.NewDecoder(created.Body).Decode(&link); err != nil {
		t.Fatal(err)
	}
	deleted := do(handler, http.MethodDelete, "/api/links/docs", "", nil)
	again := do(handler, http.MethodDelete, "/api/links/docs", "", nil)

	if created.StatusCode != http.StatusCreated || link.ShortURL != "https://go.example.com/docs" || !link.IsProtected {
		t.Errorf("created: %d %+v", created.StatusCode, link)
	}
	if deleted.StatusCode != http.StatusNoContent || again.StatusCode != http.StatusNotFound {
		t.Errorf("delete: %d, then %d", deleted.StatusCode, again.StatusCode)
	}
}

func TestAdmin_List_NeverExposesPasswordHash(t *testing.T) {
	handler := NewAdmin(newStore(t, links.NewLink{Slug: "locked", TargetURL: target, Password: "x"}), "", ui, noAuth)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/links", nil))

	if strings.Contains(recorder.Body.String(), "$2a$") {
		t.Error("the response contains a bcrypt hash")
	}
}

func TestAdmin_CrossSiteRequest_IsRejected(t *testing.T) {
	handler := NewAdmin(newStore(t), "", ui, noAuth)

	response := do(handler, http.MethodPost, "/api/links", `{"target_url":"`+target+`"}`,
		map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"})

	if response.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d, want 403", response.StatusCode)
	}
}

func signToken(t *testing.T, key *rsa.PrivateKey, claims jwt.Claims) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	token, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestAdmin_RequiresValidAccessToken(t *testing.T) {
	accessKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keys := &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{accessKey.Public()}}
	verifier := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: audience})
	claims := func(iss, aud string, expiry time.Time) jwt.Claims {
		return jwt.Claims{Issuer: iss, Audience: jwt.Audience{aud}, Expiry: jwt.NewNumericDate(expiry)}
	}
	later, earlier := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)

	cases := map[string]struct {
		token string
		want  int
	}{
		"valid":             {signToken(t, accessKey, claims(issuer, audience, later)), http.StatusOK},
		"missing":           {"", http.StatusUnauthorized},
		"expired":           {signToken(t, accessKey, claims(issuer, audience, earlier)), http.StatusUnauthorized},
		"other application": {signToken(t, accessKey, claims(issuer, "other", later)), http.StatusUnauthorized},
		"other team":        {signToken(t, accessKey, claims("https://evil.cloudflareaccess.com", audience, later)), http.StatusUnauthorized},
		"forged signature":  {signToken(t, otherKey, claims(issuer, audience, later)), http.StatusUnauthorized},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			handler := NewAdmin(newStore(t), "", ui, RequireAccess(verifier))
			headers := map[string]string{accessTokenHeader: tc.token}

			api := do(handler, http.MethodGet, "/api/links", "", headers)
			page := do(handler, http.MethodGet, "/", "", headers)

			if api.StatusCode != tc.want || page.StatusCode != tc.want {
				t.Errorf("api %d, page %d, want %d", api.StatusCode, page.StatusCode, tc.want)
			}
		})
	}
}

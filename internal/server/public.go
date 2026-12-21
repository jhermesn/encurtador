// Package server has the two HTTP handlers of the shortener: the public one only
// opens links, the admin one manages them.
package server

import (
	"embed"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/httprate"

	"github.com/jhermesn/encurtador/internal/links"
)

const (
	maxFormBytes = 4 << 10

	opensPerMinute   = 120
	unlocksPerMinute = 10
)

//go:embed templates/*.html
var templateFiles embed.FS

var pages = template.Must(template.ParseFS(templateFiles, "templates/*.html"))

type gatePage struct {
	Slug     string
	IsDenied bool
}

type public struct {
	store *links.Store
}

// NewPublic returns the handler for visitors. clientIPHeader names the header the
// reverse proxy sets with the visitor's address; empty means there is no proxy.
func NewPublic(store *links.Store, clientIPHeader string) http.Handler {
	p := public{store: store}
	limitOpens := rateLimit(opensPerMinute, clientIPHeader)
	limitUnlocks := rateLimit(unlocksPerMinute, clientIPHeader)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.Handle("GET /{slug}", limitOpens(http.HandlerFunc(p.open)))
	mux.Handle("POST /{slug}", limitUnlocks(http.HandlerFunc(p.unlock)))
	mux.HandleFunc("/", p.notFound)
	return withPublicHeaders(mux)
}

func (p public) open(w http.ResponseWriter, r *http.Request) {
	link, err := p.store.Get(r.PathValue("slug"))
	if err != nil {
		p.notFound(w, r)
		return
	}
	if link.IsProtected() {
		render(w, http.StatusOK, "gate.html", gatePage{Slug: link.Slug})
		return
	}
	http.Redirect(w, r, link.TargetURL, http.StatusFound)
}

func (p public) unlock(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	link, err := p.store.Get(r.PathValue("slug"))
	if err != nil {
		p.notFound(w, r)
		return
	}
	if link.IsProtected() && !link.MatchesPassword(r.PostFormValue("password")) {
		render(w, http.StatusUnauthorized, "gate.html", gatePage{Slug: link.Slug, IsDenied: true})
		return
	}
	http.Redirect(w, r, link.TargetURL, http.StatusSeeOther)
}

func (p public) notFound(w http.ResponseWriter, _ *http.Request) {
	render(w, http.StatusNotFound, "notfound.html", nil)
}

func render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := pages.ExecuteTemplate(w, name, data); err != nil {
		slog.Error("rendering page", "page", name, "error", err)
	}
}

func withPublicHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		// Links expire and can be deleted, so nothing may cache a redirect.
		header.Set("Cache-Control", "no-store")
		// No form-action: browsers would apply it to the redirect after the password form.
		header.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Robots-Tag", "noindex, nofollow")
		next.ServeHTTP(w, r)
	})
}

func rateLimit(requests int, clientIPHeader string) func(http.Handler) http.Handler {
	return httprate.LimitBy(requests, time.Minute, func(r *http.Request) (string, error) {
		if clientIPHeader != "" {
			if clientIP := r.Header.Get(clientIPHeader); clientIP != "" {
				return httprate.CanonicalizeIP(clientIP), nil
			}
		}
		peer, _, err := net.SplitHostPort(r.RemoteAddr)
		return httprate.CanonicalizeIP(peer), err
	})
}

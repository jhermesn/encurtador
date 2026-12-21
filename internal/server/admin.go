package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/jhermesn/encurtador/internal/links"
)

const maxJSONBytes = 16 << 10

type admin struct {
	store   *links.Store
	baseURL string
}

type createRequest struct {
	Slug      string    `json:"slug"`
	TargetURL string    `json:"target_url"`
	Password  string    `json:"password"`
	ExpiresAt time.Time `json:"expires_at"`
}

type linkResponse struct {
	Slug        string    `json:"slug"`
	ShortURL    string    `json:"short_url"`
	TargetURL   string    `json:"target_url"`
	IsProtected bool      `json:"is_protected"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at,omitzero"`
}

// problem follows RFC 9457. Code is stable, so the UI can translate it.
type problem struct {
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail"`
	Code   string `json:"code"`
}

// NewAdmin returns the handler for the owner: the JSON API and the web UI.
// authenticate wraps everything, UI included.
func NewAdmin(store *links.Store, baseURL string, ui fs.FS, authenticate func(http.Handler) http.Handler) http.Handler {
	a := admin{store: store, baseURL: baseURL}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/links", a.list)
	mux.HandleFunc("POST /api/links", a.create)
	mux.HandleFunc("DELETE /api/links/{slug}", a.delete)
	mux.Handle("GET /", http.FileServerFS(ui))
	return withAdminHeaders(authenticate(http.NewCrossOriginProtection().Handler(mux)))
}

func (a admin) list(w http.ResponseWriter, _ *http.Request) {
	active := a.store.List()
	response := make([]linkResponse, len(active))
	for i, link := range active {
		response[i] = a.toResponse(link)
	}
	writeJSON(w, http.StatusOK, response)
}

func (a admin) create(w http.ResponseWriter, r *http.Request) {
	var input createRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBytes)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_body", "the body must be a JSON object")
		return
	}
	link, err := a.store.Create(links.NewLink(input))
	if err != nil {
		writeError(w, err)
		return
	}
	slog.Info("link created", "slug", link.Slug)
	writeJSON(w, http.StatusCreated, a.toResponse(link))
}

func (a admin) delete(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if err := a.store.Delete(slug); err != nil {
		writeError(w, err)
		return
	}
	slog.Info("link deleted", "slug", slug)
	w.WriteHeader(http.StatusNoContent)
}

func (a admin) toResponse(link links.Link) linkResponse {
	return linkResponse{
		Slug:        link.Slug,
		ShortURL:    a.baseURL + "/" + link.Slug,
		TargetURL:   link.TargetURL,
		IsProtected: link.IsProtected(),
		CreatedAt:   link.CreatedAt,
		ExpiresAt:   link.ExpiresAt,
	}
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, links.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, links.ErrSlugTaken):
		writeProblem(w, http.StatusConflict, "slug_taken", err.Error())
	case errors.Is(err, links.ErrInvalidSlug):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid_slug", err.Error())
	case errors.Is(err, links.ErrInvalidTarget):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid_target", err.Error())
	case errors.Is(err, links.ErrInvalidExpiry):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid_expiry", err.Error())
	case errors.Is(err, links.ErrInvalidPassword):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid_password", err.Error())
	default:
		slog.Error("admin request failed", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal", "the change was not saved")
	}
}

func writeProblem(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	encode(w, problem{Title: http.StatusText(status), Status: status, Detail: detail, Code: code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	encode(w, body)
}

func encode(w http.ResponseWriter, body any) {
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("writing response", "error", err)
	}
}

func withAdminHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Cache-Control", "no-store")
		header.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Robots-Tag", "noindex, nofollow")
		next.ServeHTTP(w, r)
	})
}

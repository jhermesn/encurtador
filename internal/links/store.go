// Package links keeps the short links in memory and persists them to one JSON file.
package links

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/renameio/v2"
	"golang.org/x/crypto/bcrypt"
)

const (
	randomSlugLength  = 7
	maxPasswordLength = 72 // bcrypt limit, in bytes
)

var (
	ErrNotFound        = errors.New("link not found")
	ErrSlugTaken       = errors.New("slug is already in use")
	ErrInvalidSlug     = errors.New("slug must have 2 to 50 lowercase letters, digits or hyphens")
	ErrInvalidTarget   = errors.New("target must be an http or https URL")
	ErrInvalidExpiry   = errors.New("expiry must be in the future")
	ErrInvalidPassword = errors.New("password must have at most 72 bytes")

	slugPattern   = regexp.MustCompile(`^[a-z0-9-]{2,50}$`)
	reservedSlugs = []string{"healthz"}
)

type Link struct {
	Slug         string    `json:"slug"`
	TargetURL    string    `json:"target_url"`
	PasswordHash string    `json:"password_hash,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	ExpiresAt    time.Time `json:"expires_at,omitzero"`
}

func (l Link) IsProtected() bool { return l.PasswordHash != "" }

func (l Link) IsExpired(now time.Time) bool {
	return !l.ExpiresAt.IsZero() && !now.Before(l.ExpiresAt)
}

func (l Link) MatchesPassword(password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(l.PasswordHash), []byte(password)) == nil
}

// NewLink is the input to Store.Create. A zero ExpiresAt never expires and an
// empty Slug gets a random one.
type NewLink struct {
	Slug      string
	TargetURL string
	Password  string
	ExpiresAt time.Time
}

// Store serves reads from memory. Every change rewrites the file atomically, so
// a copy of it taken at any moment is a consistent backup.
type Store struct {
	path  string
	now   func() time.Time
	mu    sync.RWMutex
	links map[string]Link
}

func Open(path string) (*Store, error) {
	store := &Store{path: path, now: time.Now, links: map[string]Link{}}

	data, err := os.ReadFile(path) // #nosec G304 -- the operator sets this path
	if errors.Is(err, fs.ErrNotExist) {
		return store, store.save(store.links)
	}
	if err != nil {
		return nil, fmt.Errorf("reading links: %w", err)
	}

	var saved []Link
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	for _, link := range saved {
		store.links[link.Slug] = link
	}
	return store, nil
}

func (s *Store) Get(slug string) (Link, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	link, found := s.links[slug]
	if !found || link.IsExpired(s.now()) {
		return Link{}, ErrNotFound
	}
	return link, nil
}

// List returns the active links, newest first.
func (s *Store) List() []Link {
	s.mu.RLock()
	defer s.mu.RUnlock()

	active := make([]Link, 0, len(s.links))
	for _, link := range s.links {
		if !link.IsExpired(s.now()) {
			active = append(active, link)
		}
	}
	slices.SortFunc(active, func(a, b Link) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), strings.Compare(a.Slug, b.Slug))
	})
	return active
}

func (s *Store) Create(input NewLink) (Link, error) {
	if err := s.validate(input); err != nil {
		return Link{}, err
	}
	passwordHash, err := hashPassword(input.Password)
	if err != nil {
		return Link{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.withoutExpired()
	slug := input.Slug
	if slug == "" {
		slug = unusedRandomSlug(next)
	}
	if _, taken := next[slug]; taken {
		return Link{}, ErrSlugTaken
	}

	link := Link{
		Slug:         slug,
		TargetURL:    input.TargetURL,
		PasswordHash: passwordHash,
		CreatedAt:    s.now().UTC().Truncate(time.Second),
		ExpiresAt:    input.ExpiresAt,
	}
	next[slug] = link
	if err := s.save(next); err != nil {
		return Link{}, err
	}
	s.links = next
	return link, nil
}

func (s *Store) Delete(slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.withoutExpired()
	if _, found := next[slug]; !found {
		return ErrNotFound
	}
	delete(next, slug)
	if err := s.save(next); err != nil {
		return err
	}
	s.links = next
	return nil
}

func (s *Store) validate(input NewLink) error {
	if input.Slug != "" && (!slugPattern.MatchString(input.Slug) || slices.Contains(reservedSlugs, input.Slug)) {
		return ErrInvalidSlug
	}
	target, err := url.Parse(input.TargetURL)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return ErrInvalidTarget
	}
	if !input.ExpiresAt.IsZero() && !input.ExpiresAt.After(s.now()) {
		return ErrInvalidExpiry
	}
	if len(input.Password) > maxPasswordLength {
		return ErrInvalidPassword
	}
	return nil
}

func (s *Store) withoutExpired() map[string]Link {
	active := maps.Clone(s.links)
	maps.DeleteFunc(active, func(_ string, link Link) bool { return link.IsExpired(s.now()) })
	return active
}

func (s *Store) save(links map[string]Link) error {
	ordered := slices.SortedFunc(maps.Values(links), func(a, b Link) int { return strings.Compare(a.Slug, b.Slug) })
	if ordered == nil {
		ordered = []Link{}
	}
	data, err := json.MarshalIndent(ordered, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding links: %w", err)
	}
	if err := renameio.WriteFile(s.path, data, 0o600, renameio.WithTempDir(filepath.Dir(s.path))); err != nil {
		return fmt.Errorf("saving links: %w", err)
	}
	return nil
}

func unusedRandomSlug(links map[string]Link) string {
	for {
		slug := strings.ToLower(rand.Text()[:randomSlugLength])
		if _, taken := links[slug]; !taken {
			return slug
		}
	}
}

func hashPassword(password string) (string, error) {
	if password == "" {
		return "", nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hashing password: %w", err)
	}
	return string(hash), nil
}

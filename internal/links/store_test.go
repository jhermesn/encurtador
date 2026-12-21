package links

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const target = "https://example.com/page"

func openStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "links.json"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func mustCreate(t *testing.T, store *Store, input NewLink) Link {
	t.Helper()
	link, err := store.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func TestStore_ReopenedAfterChanges_KeepsLinks(t *testing.T) {
	store := openStore(t)
	mustCreate(t, store, NewLink{Slug: "kept", TargetURL: target, Password: "secret"})
	mustCreate(t, store, NewLink{Slug: "deleted", TargetURL: target})
	if err := store.Delete("deleted"); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(store.path)
	if err != nil {
		t.Fatal(err)
	}

	kept, err := reopened.Get("kept")
	if err != nil || kept.TargetURL != target || !kept.MatchesPassword("secret") {
		t.Errorf("kept link = %+v, %v", kept, err)
	}
	if _, err := reopened.Get("deleted"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted link error = %v, want ErrNotFound", err)
	}
}

func TestStore_Password_IsNotStoredInClear(t *testing.T) {
	store := openStore(t)
	mustCreate(t, store, NewLink{Slug: "locked", TargetURL: target, Password: "hunter2-plain"})

	data, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(data), "hunter2-plain") {
		t.Error("the file contains the plain password")
	}
}

func TestStore_ExpiredLink_IsGoneAndItsSlugIsFree(t *testing.T) {
	store := openStore(t)
	mustCreate(t, store, NewLink{Slug: "event", TargetURL: target, ExpiresAt: time.Now().Add(time.Hour)})

	store.now = func() time.Time { return time.Now().Add(2 * time.Hour) }

	if _, err := store.Get("event"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get error = %v, want ErrNotFound", err)
	}
	if active := store.List(); len(active) != 0 {
		t.Errorf("List = %v, want empty", active)
	}
	mustCreate(t, store, NewLink{Slug: "event", TargetURL: target})
}

func TestStore_InvalidInput_IsRejected(t *testing.T) {
	cases := map[string]struct {
		input NewLink
		want  error
	}{
		"taken slug":        {NewLink{Slug: "taken", TargetURL: target}, ErrSlugTaken},
		"short slug":        {NewLink{Slug: "a", TargetURL: target}, ErrInvalidSlug},
		"slug with slash":   {NewLink{Slug: "a/b", TargetURL: target}, ErrInvalidSlug},
		"reserved slug":     {NewLink{Slug: "healthz", TargetURL: target}, ErrInvalidSlug},
		"javascript target": {NewLink{TargetURL: "javascript:alert(1)"}, ErrInvalidTarget},
		"relative target":   {NewLink{TargetURL: "/page"}, ErrInvalidTarget},
		"past expiry":       {NewLink{TargetURL: target, ExpiresAt: time.Now().Add(-time.Second)}, ErrInvalidExpiry},
		"long password":     {NewLink{TargetURL: target, Password: strings.Repeat("a", 73)}, ErrInvalidPassword},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			store := openStore(t)
			mustCreate(t, store, NewLink{Slug: "taken", TargetURL: target})

			_, err := store.Create(tc.input)

			if !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestStore_ConcurrentCreates_KeepEveryLink(t *testing.T) {
	store := openStore(t)
	const total = 50
	var wg sync.WaitGroup
	for range total {
		wg.Go(func() {
			if _, err := store.Create(NewLink{TargetURL: target}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	reopened, err := Open(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if saved := len(reopened.List()); saved != total {
		t.Errorf("saved links = %d, want %d", saved, total)
	}
}

func TestStore_SaveFails_LeavesMemoryUnchanged(t *testing.T) {
	store := openStore(t)
	store.path = filepath.Join(t.TempDir(), "missing", "links.json")

	_, err := store.Create(NewLink{Slug: "lost", TargetURL: target})

	if err == nil {
		t.Fatal("Create succeeded without saving")
	}
	if _, err := store.Get("lost"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get error = %v, want ErrNotFound", err)
	}
}

func TestOpen_CorruptFile_FailsInsteadOfStartingEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "links.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(path); err == nil {
		t.Error("Open accepted a corrupt file")
	}
}

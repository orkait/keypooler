package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/orkait/keypooler/internal/crypto"
	"github.com/orkait/keypooler/internal/db"
	"github.com/orkait/keypooler/internal/keypool"
	"github.com/orkait/keypooler/internal/writeback"
	"github.com/rs/zerolog"
)

type ownStore struct {
	consumerDB
	created *db.Key
	deleted string
}

func (*ownStore) GetAllKeys(context.Context) ([]*db.Key, error) {
	return []*db.Key{
		{ID: "mine", Name: "apify-1", KeyValue: "v-mine", TierID: "ctf", IsActive: true},
		{ID: "theirs", Name: "gemini-1", KeyValue: "v-theirs", TierID: "other", IsActive: true},
	}, nil
}

func (*ownStore) TierFeaturesByTier(context.Context) (map[string][]*db.TierFeature, error) {
	return map[string][]*db.TierFeature{
		"ctf":   {{TierID: "ctf", Feature: "ctf_apify", RateLimit: 10, WindowSeconds: 60}},
		"other": {{TierID: "other", Feature: "gemini", RateLimit: 10, WindowSeconds: 60}},
	}, nil
}

func (*ownStore) KeySecretsByKey(context.Context) (map[string][]*db.KeySecret, error) {
	return nil, nil
}

func (*ownStore) GetConsumerScopes(context.Context, string) ([]string, error) {
	return []string{"ctf"}, nil
}

func (*ownStore) GetTierByName(_ context.Context, name string) (*db.Tier, error) {
	return &db.Tier{ID: name, Name: name}, nil
}

func (o *ownStore) CreateKey(_ context.Context, key *db.Key, _ []*db.KeySecret) error {
	o.created = key
	return nil
}

func (o *ownStore) DeleteKey(_ context.Context, id string) error {
	o.deleted = id
	return nil
}

func ownServer(t *testing.T) (*ownStore, http.Handler) {
	t.Helper()
	store := &ownStore{consumerDB: consumerDB{active: true}}
	sealer, _ := crypto.NewSealer("", "")
	pool, err := keypool.NewManager(store, sealer, writeback.New(nil, zerolog.Nop()), zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	s := authServer(&store.consumerDB)
	s.DB, s.Pool, s.Sealer, s.Usage = store, pool, sealer, writeback.New(nil, zerolog.Nop())
	return store, NewRouter(s)
}

type liveStore struct {
	ownStore
	keys []*db.Key
}

func (l *liveStore) GetAllKeys(context.Context) ([]*db.Key, error) { return l.keys, nil }

func (l *liveStore) CreateKey(_ context.Context, key *db.Key, _ []*db.KeySecret) error {
	l.keys = append(l.keys, key)
	return nil
}

func (l *liveStore) DeleteKey(_ context.Context, id string) error {
	kept := l.keys[:0]
	for _, key := range l.keys {
		if key.ID != id {
			kept = append(kept, key)
		}
	}
	l.keys = kept
	return nil
}

func TestAKeyAddedOrRemovedByAConsumerIsDrawnOrGoneAtOnce(t *testing.T) {
	store := &liveStore{ownStore: ownStore{consumerDB: consumerDB{active: true}}}
	sealer, _ := crypto.NewSealer("", "")
	pool, err := keypool.NewManager(store, sealer, writeback.New(nil, zerolog.Nop()), zerolog.Nop())
	if err != nil {
		t.Fatal(err)
	}
	s := authServer(&store.consumerDB)
	s.DB, s.Pool, s.Sealer, s.Usage = store, pool, sealer, writeback.New(nil, zerolog.Nop())
	h := NewRouter(s)

	w := call(h, http.MethodPost, "/own/keys", consumerToken, `{"name":"n","key":"fresh","tier":"ctf"}`)
	var added addedKey
	_ = json.Unmarshal(w.Body.Bytes(), &added)
	draw := func() *httptest.ResponseRecorder {
		return call(h, http.MethodGet, "/key/"+added.ID+"?feature=ctf_apify", consumerToken, "")
	}
	if w := draw(); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "fresh") {
		t.Fatalf("a key just added answered %d %s", w.Code, w.Body)
	}
	if w := call(h, http.MethodDelete, "/own/keys/"+added.ID, consumerToken, ""); w.Code != http.StatusOK {
		t.Fatalf("delete answered %d", w.Code)
	}
	if w := draw(); w.Code != http.StatusNotFound {
		t.Fatalf("a key just removed answered %d", w.Code)
	}
}

func TestAConsumerSeesAndChangesKeysOnlyInTheTiersItWasGranted(t *testing.T) {
	store, h := ownServer(t)

	w := call(h, http.MethodGet, "/own/keys", consumerToken, "")
	var listed []listedKey
	_ = json.Unmarshal(w.Body.Bytes(), &listed)
	if w.Code != http.StatusOK || len(listed) != 1 || listed[0].ID != "mine" {
		t.Fatalf("list answered %d %s", w.Code, w.Body)
	}
	if body := w.Body.String(); strings.Contains(body, "v-mine") || strings.Contains(body, "theirs") {
		t.Fatalf("list leaked a value or another tier: %s", body)
	}

	if w := call(h, http.MethodPost, "/own/keys", consumerToken, `{"name":"n","key":"sk","tier":"ctf"}`); w.Code != http.StatusCreated ||
		store.created == nil || store.created.TierID != "ctf" {
		t.Fatalf("add to its own tier answered %d %s", w.Code, w.Body)
	}
	store.created = nil
	if w := call(h, http.MethodPost, "/own/keys", consumerToken, `{"name":"n","key":"sk","tier":"other"}`); w.Code != http.StatusForbidden ||
		store.created != nil {
		t.Fatalf("add to another tier answered %d and stored %+v", w.Code, store.created)
	}

	if w := call(h, http.MethodDelete, "/own/keys/theirs", consumerToken, ""); w.Code != http.StatusForbidden || store.deleted != "" {
		t.Fatalf("deleting another tier's key answered %d, deleted %q", w.Code, store.deleted)
	}
	if w := call(h, http.MethodDelete, "/own/keys/mine", consumerToken, ""); w.Code != http.StatusOK || store.deleted != "mine" {
		t.Fatalf("deleting its own key answered %d, deleted %q", w.Code, store.deleted)
	}

	for _, route := range []string{"GET /own/keys", "POST /own/keys", "DELETE /own/keys/mine"} {
		method, path, _ := strings.Cut(route, " ")
		if w := call(h, method, path, adminToken, `{"name":"n","key":"sk","tier":"ctf"}`); w.Code != http.StatusForbidden {
			t.Errorf("%s with the admin token answered %d, want 403", route, w.Code)
		}
	}
}

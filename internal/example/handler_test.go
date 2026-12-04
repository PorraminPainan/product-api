package example

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeStore เป็น Store ในหน่วยความจำ ทำให้เทส handler ได้โดยไม่ต้องมี DB
type fakeStore struct {
	mu     sync.Mutex
	nextID int64
	items  map[int64]Example
	err    error // ตั้งค่าเพื่อจำลอง DB พัง
}

func newFakeStore() *fakeStore { return &fakeStore{nextID: 1, items: map[int64]Example{}} }

func (f *fakeStore) Create(_ context.Context, in Input) (Example, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return Example{}, f.err
	}
	now := time.Now()
	p := Example{f.nextID, in.Name, in.Price, in.Stock, now, now}
	f.items[p.ID] = p
	f.nextID++
	return p, nil
}

func (f *fakeStore) Get(_ context.Context, id int64) (Example, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return Example{}, f.err
	}
	p, ok := f.items[id]
	if !ok {
		return Example{}, ErrNotFound
	}
	return p, nil
}

func (f *fakeStore) List(_ context.Context, limit, offset int) ([]Example, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	var out []Example
	for id := int64(1); id < f.nextID; id++ {
		if p, ok := f.items[id]; ok {
			out = append(out, p)
		}
	}
	if offset >= len(out) {
		return nil, nil
	}
	out = out[offset:]
	if limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) Update(_ context.Context, id int64, in Input) (Example, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.items[id]
	if !ok {
		return Example{}, ErrNotFound
	}
	p.Name, p.Price, p.Stock, p.UpdatedAt = in.Name, in.Price, in.Stock, time.Now()
	f.items[id] = p
	return p, nil
}

func (f *fakeStore) Delete(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.items[id]; !ok {
		return ErrNotFound
	}
	delete(f.items, id)
	return nil
}

func newTestServer(store Store) http.Handler {
	mux := http.NewServeMux()
	NewHandler(store, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	return mux
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCreate(t *testing.T) {
	h := newTestServer(newFakeStore())

	rec := do(t, h, "POST", "/examples", `{"name":"Example A","price":129900,"stock":10}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if loc := rec.Header().Get("Location"); loc != "/examples/1" {
		t.Errorf("Location = %q", loc)
	}
	var p Example
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil || p.Name != "Example A" {
		t.Errorf("body = %+v, %v", p, err)
	}
}

func TestCreateBadRequests(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{"malformed json", `{`, http.StatusBadRequest},
		{"unknown field", `{"name":"A","price":1,"stock":1,"color":"red"}`, http.StatusBadRequest},
		{"empty name", `{"name":"","price":1,"stock":1}`, http.StatusUnprocessableEntity},
		{"negative price", `{"name":"A","price":-5,"stock":1}`, http.StatusUnprocessableEntity},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, newTestServer(newFakeStore()), "POST", "/examples", tc.body)
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

func TestGet(t *testing.T) {
	h := newTestServer(newFakeStore())
	do(t, h, "POST", "/examples", `{"name":"Mouse","price":50000,"stock":3}`)

	tests := []struct {
		name string
		path string
		want int
	}{
		{"found", "/examples/1", http.StatusOK},
		{"not found", "/examples/99", http.StatusNotFound},
		{"not a number", "/examples/abc", http.StatusBadRequest},
		{"zero id", "/examples/0", http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if rec := do(t, h, "GET", tc.path, ""); rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestListEmptyIsArray(t *testing.T) {
	rec := do(t, newTestServer(newFakeStore()), "GET", "/examples", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}

func TestListQueryValidation(t *testing.T) {
	h := newTestServer(newFakeStore())
	for _, path := range []string{"/examples?limit=0", "/examples?limit=101", "/examples?offset=-1", "/examples?limit=x"} {
		if rec := do(t, h, "GET", path, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", path, rec.Code)
		}
	}
}

func TestUpdateAndDelete(t *testing.T) {
	h := newTestServer(newFakeStore())
	do(t, h, "POST", "/examples", `{"name":"Old","price":1,"stock":1}`)

	rec := do(t, h, "PUT", "/examples/1", `{"name":"New","price":2,"stock":2}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"New"`) {
		t.Fatalf("update: status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "PUT", "/examples/99", `{"name":"X","price":1,"stock":1}`); rec.Code != http.StatusNotFound {
		t.Errorf("update missing: status = %d", rec.Code)
	}

	if rec := do(t, h, "DELETE", "/examples/1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: status = %d", rec.Code)
	}
	if rec := do(t, h, "GET", "/examples/1", ""); rec.Code != http.StatusNotFound {
		t.Errorf("get after delete: status = %d", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/examples/1", ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete twice: status = %d", rec.Code)
	}
}

func TestInternalErrorHidesDetails(t *testing.T) {
	store := newFakeStore()
	store.err = errors.New("connection refused to 10.0.0.5")
	rec := do(t, newTestServer(store), "GET", "/examples/1", "")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "10.0.0.5") {
		t.Error("response leaks internal error details")
	}
}

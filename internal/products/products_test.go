package products

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"
)

// fakeStore lets these tests specify the HTTP contract before the product
// implementation and its real persistence layer exist.
type fakeStore struct {
	items  map[int64]Product
	nextID int64
	err    error
}

func newFakeStore() *fakeStore {
	return &fakeStore{items: make(map[int64]Product), nextID: 1}
}

func (s *fakeStore) Create(_ context.Context, in Input) (Product, error) {
	if s.err != nil {
		return Product{}, s.err
	}
	now := time.Now().UTC()
	p := Product{ID: s.nextID, Name: in.Name, Price: in.Price, Stock: in.Stock, CreatedAt: now, UpdatedAt: now}
	s.items[p.ID] = p
	s.nextID++
	return p, nil
}

func (s *fakeStore) Get(_ context.Context, id int64) (Product, error) {
	if s.err != nil {
		return Product{}, s.err
	}
	p, ok := s.items[id]
	if !ok {
		return Product{}, ErrNotFound
	}
	return p, nil
}

func (s *fakeStore) List(_ context.Context, limit, offset int) ([]Product, error) {
	if s.err != nil {
		return nil, s.err
	}
	items := make([]Product, 0, len(s.items))
	for _, p := range s.items {
		items = append(items, p)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	if offset >= len(items) {
		return []Product{}, nil
	}
	items = items[offset:]
	if limit < len(items) {
		items = items[:limit]
	}
	return items, nil
}

func (s *fakeStore) Update(_ context.Context, id int64, in Input) (Product, error) {
	if s.err != nil {
		return Product{}, s.err
	}
	p, ok := s.items[id]
	if !ok {
		return Product{}, ErrNotFound
	}
	p.Name, p.Price, p.Stock = in.Name, in.Price, in.Stock
	p.UpdatedAt = p.UpdatedAt.Add(time.Second)
	s.items[id] = p
	return p, nil
}

func (s *fakeStore) Delete(_ context.Context, id int64) error {
	if s.err != nil {
		return s.err
	}
	if _, ok := s.items[id]; !ok {
		return ErrNotFound
	}
	delete(s.items, id)
	return nil
}

func newTestHandler(store Store) http.Handler {
	mux := http.NewServeMux()
	NewHandler(store, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	return mux
}

func request(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestInputValidate(t *testing.T) {
	tests := []struct {
		name      string
		input     Input
		wantField string
	}{
		{name: "valid product", input: Input{Name: "Keyboard", Price: 129900, Stock: 10}},
		{name: "zero price and stock are allowed", input: Input{Name: "Free sample"}},
		{name: "name is required", input: Input{Price: 100, Stock: 1}, wantField: "name"},
		{name: "whitespace name is required", input: Input{Name: "   ", Price: 100, Stock: 1}, wantField: "name"},
		{name: "name is at most 100 characters", input: Input{Name: strings.Repeat("a", 101)}, wantField: "name"},
		{name: "price cannot be negative", input: Input{Name: "Item", Price: -1}, wantField: "price"},
		{name: "stock cannot be negative", input: Input{Name: "Item", Stock: -1}, wantField: "stock"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.input.Validate()
			if tc.wantField == "" {
				if err != nil {
					t.Fatalf("Validate() error = %v, want nil", err)
				}
				return
			}
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) || validationErr.Field != tc.wantField {
				t.Fatalf("Validate() error = %v, want ValidationError for %q", err, tc.wantField)
			}
		})
	}
}

func TestInputValidateTrimsName(t *testing.T) {
	in := Input{Name: "  Keyboard  ", Price: 1, Stock: 1}
	if err := in.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if in.Name != "Keyboard" {
		t.Errorf("Validate() name = %q, want trimmed name", in.Name)
	}
}

func TestCreateProduct(t *testing.T) {
	rec := request(t, newTestHandler(newFakeStore()), http.MethodPost, "/products",
		`{"name":"Keyboard","price":129900,"stock":10}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s; want 201", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Location"); got != "/products/1" {
		t.Errorf("Location = %q, want /products/1", got)
	}
	var product Product
	if err := json.NewDecoder(rec.Body).Decode(&product); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if product.ID != 1 || product.Name != "Keyboard" || product.Price != 129900 || product.Stock != 10 {
		t.Errorf("created product = %+v", product)
	}
	if product.CreatedAt.IsZero() || product.UpdatedAt.IsZero() {
		t.Errorf("created and updated timestamps should be set: %+v", product)
	}
}

func TestCreateRejectsMalformedUnknownAndInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{name: "malformed JSON", body: `{`, want: http.StatusBadRequest},
		{name: "unknown field", body: `{"name":"A","price":1,"stock":1,"color":"red"}`, want: http.StatusBadRequest},
		{name: "empty name", body: `{"name":"","price":1,"stock":1}`, want: http.StatusUnprocessableEntity},
		{name: "negative price", body: `{"name":"A","price":-1,"stock":1}`, want: http.StatusUnprocessableEntity},
		{name: "negative stock", body: `{"name":"A","price":1,"stock":-1}`, want: http.StatusUnprocessableEntity},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := request(t, newTestHandler(newFakeStore()), http.MethodPost, "/products", tc.body)
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

func TestGetProduct(t *testing.T) {
	h := newTestHandler(newFakeStore())
	request(t, h, http.MethodPost, "/products", `{"name":"Mouse","price":50000,"stock":3}`)

	tests := []struct {
		name string
		path string
		want int
	}{
		{name: "found", path: "/products/1", want: http.StatusOK},
		{name: "not found", path: "/products/99", want: http.StatusNotFound},
		{name: "id is not numeric", path: "/products/abc", want: http.StatusBadRequest},
		{name: "id must be positive", path: "/products/0", want: http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := request(t, h, http.MethodGet, tc.path, "")
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestListProductsEmptyReturnsArray(t *testing.T) {
	rec := request(t, newTestHandler(newFakeStore()), http.MethodGet, "/products", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Errorf("empty list body = %s, want data as empty JSON array", rec.Body)
	}
}

func TestListProductsSupportsLimitAndOffset(t *testing.T) {
	h := newTestHandler(newFakeStore())
	for _, name := range []string{"A", "B", "C"} {
		body := `{"name":"` + name + `","price":1,"stock":1}`
		if rec := request(t, h, http.MethodPost, "/products", body); rec.Code != http.StatusCreated {
			t.Fatalf("create %s: status = %d, body = %s", name, rec.Code, rec.Body)
		}
	}
	rec := request(t, h, http.MethodGet, "/products?limit=2&offset=1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var response struct {
		Data   []Product `json:"data"`
		Limit  int       `json:"limit"`
		Offset int       `json:"offset"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(response.Data) != 2 || response.Data[0].Name != "B" || response.Data[1].Name != "C" {
		t.Errorf("page data = %+v, want B and C", response.Data)
	}
	if response.Limit != 2 || response.Offset != 1 {
		t.Errorf("pagination = limit %d, offset %d; want 2, 1", response.Limit, response.Offset)
	}
}

func TestListProductsRejectsInvalidPagination(t *testing.T) {
	h := newTestHandler(newFakeStore())
	for _, path := range []string{
		"/products?limit=0",
		"/products?limit=101",
		"/products?limit=abc",
		"/products?offset=-1",
	} {
		if rec := request(t, h, http.MethodGet, path, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", path, rec.Code)
		}
	}
}

func TestUpdateProductAndRejectsMissingOrInvalidProduct(t *testing.T) {
	h := newTestHandler(newFakeStore())
	request(t, h, http.MethodPost, "/products", `{"name":"Old","price":100,"stock":2}`)

	rec := request(t, h, http.MethodPut, "/products/1", `{"name":"New","price":200,"stock":3}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"New"`) {
		t.Fatalf("update: status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec := request(t, h, http.MethodPut, "/products/99", `{"name":"Missing","price":1,"stock":1}`); rec.Code != http.StatusNotFound {
		t.Errorf("update missing product: status = %d, want 404", rec.Code)
	}
	if rec := request(t, h, http.MethodPut, "/products/1", `{"name":"","price":1,"stock":1}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("update invalid product: status = %d, want 422", rec.Code)
	}
}

func TestDeleteProduct(t *testing.T) {
	h := newTestHandler(newFakeStore())
	request(t, h, http.MethodPost, "/products", `{"name":"Mouse","price":50000,"stock":3}`)

	if rec := request(t, h, http.MethodDelete, "/products/1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: status = %d, want 204", rec.Code)
	}
	if rec := request(t, h, http.MethodGet, "/products/1", ""); rec.Code != http.StatusNotFound {
		t.Errorf("get after delete: status = %d, want 404", rec.Code)
	}
	if rec := request(t, h, http.MethodDelete, "/products/1", ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete missing product: status = %d, want 404", rec.Code)
	}
}

func TestUnexpectedStoreErrorDoesNotLeakDetails(t *testing.T) {
	store := newFakeStore()
	store.err = errors.New("database password=secret-value")
	rec := request(t, newTestHandler(store), http.MethodGet, "/products/1", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret-value") {
		t.Errorf("response exposed internal error: %s", rec.Body)
	}
}

// TestCreateRejectsTrailingJSONData (Level 1 - Red Phase)
// ทดสอบว่าเมื่อส่ง JSON ซ้อนมาเกิน 1 ก้อน ระบบต้องปฏิเสธด้วย 400 Bad Request
func TestCreateRejectsTrailingJSONData(t *testing.T) {
	// Arrange: เตรียม handler ที่ใช้ fakeStore เพื่อเทสเฉพาะชั้น HTTP
	h := newTestHandler(newFakeStore())

	// Act: ส่ง JSON ที่มีก้อนข้อมูลส่วนเกินต่อท้าย
	rec := request(t, h, http.MethodPost, "/products",
		`{"name":"Keyboard","price":100,"stock":1}{"extra":true}`)

	// Assert: ปัจจุบัน decodeInput ยังไม่ได้เช็ก token ที่เหลือหลัง Decode รอบแรก
	// เทสนี้จะพัง (Red) จนกว่าน้องๆ จะแก้ให้ตรวจ io.EOF หลัง Decode
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body)
	}
}

// TestAdjustStock (Level 2 - Red Phase)
// ทดสอบ Contract ของ Endpoint ใหม่: POST /products/{id}/stock
func TestAdjustStock(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		wantStock  int // ตรวจค่าสต็อกล่าสุด (ใช้เมื่อคาดหวังว่าจะปรับสำเร็จ หรือตรวจว่าสต็อกเดิมไม่พัง)
		checkStock bool
	}{
		{
			name:       "เติมสต็อกสำเร็จ",
			path:       "/products/1/stock",
			body:       `{"delta":5}`,
			wantStatus: http.StatusOK,
			wantStock:  8, // สต็อกตั้งต้น 3 + 5 = 8
			checkStock: true,
		},
		{
			name:       "หักสต็อกสำเร็จ",
			path:       "/products/1/stock",
			body:       `{"delta":-2}`,
			wantStatus: http.StatusOK,
			wantStock:  1, // สต็อกตั้งต้น 3 - 2 = 1
			checkStock: true,
		},
		{
			name:       "หักสต็อกเกินที่มีต้องคืน 409 และสต็อกเดิมห้ามเปลี่ยน",
			path:       "/products/1/stock",
			body:       `{"delta":-4}`,
			wantStatus: http.StatusConflict,
			wantStock:  3, // ต้องยังเหลือ 3 ชิ้นเท่าเดิม ห้ามติดลบ
			checkStock: true,
		},
		{
			name:       "delta เป็น 0 ต้องคืน 422 Validation Error",
			path:       "/products/1/stock",
			body:       `{"delta":0}`,
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name:       "ไม่พบสินค้าต้องคืน 404",
			path:       "/products/99/stock",
			body:       `{"delta":1}`,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "id ไม่ใช่ตัวเลขบวกต้องคืน 400",
			path:       "/products/abc/stock",
			body:       `{"delta":1}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "JSON ผิดรูปแบบต้องคืน 400",
			path:       "/products/1/stock",
			body:       `{`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange: สร้างสินค้าตั้งต้นไว้ 1 ชิ้น (id=1, stock=3) แยกอิสระในแต่ละ subtest
			h := newTestHandler(newFakeStore())
			createRec := request(t, h, http.MethodPost, "/products",
				`{"name":"Comic Book","price":100,"stock":3}`)
			if createRec.Code != http.StatusCreated {
				t.Fatalf("setup create failed: status = %d, body = %s", createRec.Code, createRec.Body)
			}

			// Act: ยิงคำสั่งปรับสต็อกตามเคสทดสอบ
			rec := request(t, h, http.MethodPost, tc.path, tc.body)

			// Assert 1: ตรวจสอบ HTTP Status Code
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tc.wantStatus, rec.Body)
			}
			// กรณี 404 ต้องมาจาก handler (JSON "product not found") ไม่ใช่ 404 page not found ของ ServeMux
			if tc.wantStatus == http.StatusNotFound && !strings.Contains(rec.Body.String(), "product not found") {
				t.Fatalf("404 body = %s, want JSON error from handler", rec.Body)
			}

			// Assert 2: ตรวจสอบค่าสต็อกล่าสุดผ่าน GET /products/1 เพื่อยืนยันความถูกต้องของข้อมูลใน Store
			if tc.checkStock {
				getRec := request(t, h, http.MethodGet, "/products/1", "")
				if getRec.Code != http.StatusOK {
					t.Fatalf("get after adjust failed: status = %d", getRec.Code)
				}
				var got Product
				if err := json.NewDecoder(getRec.Body).Decode(&got); err != nil {
					t.Fatalf("decode product: %v", err)
				}
				if got.Stock != tc.wantStock {
					t.Errorf("stock = %d, want %d", got.Stock, tc.wantStock)
				}
			}
		})
	}
}

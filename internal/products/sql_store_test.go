package products

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

// TestSQLStoreCRUDLifecycle (Level 4)
// ทดสอบการอ่านเขียนข้อมูลจริงผ่าน SQLStore + JSON simulator โดยแยกไฟล์ต่อ 1 เทสด้วย t.TempDir()
func TestSQLStoreCRUDLifecycle(t *testing.T) {
	ctx := context.Background()

	// Arrange: สร้างไฟล์ JSON ชั่วคราว (Go จะลบให้อัตโนมัติหลังจบเทส)
	dbPath := filepath.Join(t.TempDir(), "products.json")
	db, err := OpenJSONDB(dbPath)
	if err != nil {
		t.Fatalf("OpenJSONDB() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	store := NewSQLStore(db)

	// 1. Create: สร้างสินค้าใหม่และตรวจว่าได้ ID และ timestamp กลับมา
	created, err := store.Create(ctx, Input{Name: "Dragon Ball", Price: 100, Stock: 2})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID != 1 || created.Name != "Dragon Ball" || created.Stock != 2 {
		t.Fatalf("created = %+v, unexpected fields", created)
	}

	// 2. Get: ดึงข้อมูลตาม ID ต้องเจอสินค้าที่เพิ่งสร้าง
	got, err := store.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Name != "Dragon Ball" || got.Price != 100 {
		t.Errorf("Get() = %+v", got)
	}

	// 3. Update: แก้ไขข้อมูลและตรวจว่าค่าอัปเดตจริง
	updated, err := store.Update(ctx, created.ID, Input{Name: "Dragon Ball Vol.2", Price: 120, Stock: 5})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Name != "Dragon Ball Vol.2" || updated.Stock != 5 {
		t.Errorf("Update() = %+v", updated)
	}

	// 4. Delete: ลบข้อมูลออก แล้วลอง Get ซ้ำต้องได้ ErrNotFound
	if err := store.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := store.Get(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get() after Delete() error = %v, want ErrNotFound", err)
	}
}

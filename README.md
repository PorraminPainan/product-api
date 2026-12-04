# example-crud

RESTful CRUD API ด้วย Go (`net/http` + `database/sql`) ที่ส่งคำสั่ง SQL ไปยัง driver จำลองซึ่งอ่านเขียน JSON ไม่ต้องติดตั้ง PostgreSQL หรือ Docker

## เริ่มใช้งาน

```bash
make run         # เปิด server ที่ :8080
```

ข้อมูล examples เก็บใน `data/examples.json` และ products เก็บใน `data/products.json` ผ่าน SQL simulator แยกคนละไฟล์ ทั้งคู่คงข้อมูลหลังปิดโปรแกรม (ดู `.env.example` เพื่อเปลี่ยนตำแหน่งไฟล์และพอร์ต)

## SQL simulator

`internal/example/sql_store.go` และ `internal/products/sql_store.go` แสดงคำสั่ง `INSERT`, `SELECT`, `UPDATE` และ `DELETE` ผ่าน `database/sql` ส่วน `internal/sqlsim` รวม driver และ JSON file store ที่ใช้ร่วมกันไว้ โดย `json_driver.go` ของแต่ละ package ระบุชื่อตารางที่ simulator ใช้

ผู้เรียนจึงได้ฝึกอ่านและเขียน SQL รวมถึงการใช้ placeholders (`$1`, `$2`, ...) แต่ driver นี้ไม่ใช่ PostgreSQL และไม่รองรับ SQL ทั่วไป เช่น transaction, prepared statement, JOIN หรือ DDL

## Swagger UI (ลองเรียก API ผ่าน browser)

หลัง `make run` เปิด **http://localhost:8080/docs** แล้วกด "Try it out" ได้เลย
(ถ้าเปลี่ยน `PORT` ให้เปลี่ยนเลขพอร์ตตาม) spec อยู่ที่ `docs/openapi.yaml`
หน้านี้โหลด Swagger UI จาก CDN จึงต้องต่ออินเทอร์เน็ตตอนเปิดดู

## โครงสร้าง

```
cmd/api/main.go                  จุดเริ่ม: ต่อ config → database/sql → handler → server
internal/config/                 อ่าน env
internal/example/example.go      model, validation, interface Store
internal/example/handler.go      HTTP layer
internal/example/sql_store.go    SQL CRUD ผ่าน database/sql
internal/example/json_driver.go  เลือกตาราง examples ให้ simulator กลาง
internal/products/sql_store.go   Product SQL CRUD ผ่าน database/sql
internal/products/json_driver.go เลือกตาราง products ให้ simulator กลาง
internal/sqlsim/sqlsim.go        driver และ JSON file store ที่ใช้ร่วมกัน
docs/                            OpenAPI spec + Swagger UI
```

## Endpoints

| Method | Path | ผลลัพธ์ |
|---|---|---|
| POST | /examples | 201 + Location |
| GET | /examples?limit=20&offset=0 | 200 `{"data":[...]}` |
| GET | /examples/{id} | 200 / 404 |
| PUT | /examples/{id} | 200 / 404 / 422 |
| DELETE | /examples/{id} | 204 / 404 |
| POST | /products | 201 + Location |
| GET | /products?limit=20&offset=0 | 200 `{"data":[...]}` |
| GET | /products/{id} | 200 / 404 |
| PUT | /products/{id} | 200 / 404 / 422 |
| DELETE | /products/{id} | 204 / 404 |
| GET | /healthz | 200 |
| GET | /docs | Swagger UI |

`price` เป็นจำนวนเต็มหน่วยสตางค์ (เช่น 1,299 บาท = `129900`)

```bash
curl -i -X POST localhost:8080/examples \
  -d '{"name":"Example A","price":129900,"stock":10}'
curl localhost:8080/examples
curl -X PUT localhost:8080/examples/1 -d '{"name":"Example A Updated","price":159900,"stock":5}'
curl -i -X DELETE localhost:8080/examples/1
```

## เทส

```bash
make test               # รันเทส (ไม่ต้องมีฐานข้อมูล)
```

## กฎของโปรเจกต์

- Handler พึ่ง `Store` interface ไม่รู้จักวิธีเก็บข้อมูล → เทสด้วย fake ได้
- Error ที่ไม่คาดคิดตอบ 500 แบบไม่เปิดเผยรายละเอียด แต่ log ไว้
- Validation อยู่ใน `Input.Validate()` (โค้ดล้วน เทสง่าย)
- JSON driver นี้เป็น simulator สำหรับการฝึก; เมื่อเรียน SQL เบื้องต้นแล้ว สลับไปใช้ PostgreSQL driver ได้

// Package sqlsim provides a small database/sql driver backed by JSON files.
// It intentionally supports only the CRUD SQL used in this training project.
package sqlsim

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const DriverName = "json-sql-simulator"

type Record struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Price     int64     `json:"price"`
	Stock     int       `json:"stock"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

var ErrNotFound = errors.New("record not found")

type FileStore struct {
	mu     sync.RWMutex
	path   string
	items  map[int64]Record
	nextID int64
}

var stores = struct {
	sync.Mutex
	byPath map[string]*FileStore
}{byPath: make(map[string]*FileStore)}
var register sync.Once

func OpenDB(path, table string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	register.Do(func() { sql.Register(DriverName, jsonDriver{}) })
	return sql.Open(DriverName, table+"|"+abs)
}

func openStore(path string) (*FileStore, error) {
	stores.Lock()
	defer stores.Unlock()
	if s := stores.byPath[path]; s != nil {
		return s, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	s := &FileStore{path: path, items: map[int64]Record{}, nextID: 1}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		var records []Record
		if err := json.Unmarshal(data, &records); err != nil {
			return nil, err
		}
		for _, r := range records {
			s.items[r.ID] = r
			if r.ID >= s.nextID {
				s.nextID = r.ID + 1
			}
		}
	}
	stores.byPath[path] = s
	return s, nil
}

func (s *FileStore) save() error {
	records := make([]Record, 0, len(s.items))
	for _, r := range s.items {
		records = append(records, r)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	b, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, append(b, '\n'), 0o644)
}
func (s *FileStore) Create(ctx context.Context, in Record) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	r := in
	r.ID = s.nextID
	r.CreatedAt = now
	r.UpdatedAt = now
	s.items[r.ID] = r
	s.nextID++
	if err := s.save(); err != nil {
		delete(s.items, r.ID)
		s.nextID--
		return Record{}, err
	}
	return r, nil
}
func (s *FileStore) Get(ctx context.Context, id int64) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.items[id]
	if !ok {
		return Record{}, ErrNotFound
	}
	return r, nil
}
func (s *FileStore) List(ctx context.Context, limit, offset int) ([]Record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rs := make([]Record, 0, len(s.items))
	for _, r := range s.items {
		rs = append(rs, r)
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].ID < rs[j].ID })
	if offset >= len(rs) {
		return []Record{}, nil
	}
	end := offset + limit
	if end > len(rs) {
		end = len(rs)
	}
	return rs[offset:end], nil
}
func (s *FileStore) Update(ctx context.Context, id int64, in Record) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.items[id]
	if !ok {
		return Record{}, ErrNotFound
	}
	prev := r
	r.Name, r.Price, r.Stock, r.UpdatedAt = in.Name, in.Price, in.Stock, time.Now().UTC()
	s.items[id] = r
	if err := s.save(); err != nil {
		s.items[id] = prev
		return Record{}, err
	}
	return r, nil
}
func (s *FileStore) Delete(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.items[id]
	if !ok {
		return ErrNotFound
	}
	delete(s.items, id)
	if err := s.save(); err != nil {
		s.items[id] = r
		return err
	}
	return nil
}

type jsonDriver struct{}

func (jsonDriver) Open(name string) (driver.Conn, error) {
	parts := strings.SplitN(name, "|", 2)
	if len(parts) != 2 {
		return nil, errors.New("invalid JSON SQL simulator data source")
	}
	s, err := openStore(parts[1])
	if err != nil {
		return nil, err
	}
	return &conn{table: parts[0], store: s}, nil
}

type conn struct {
	table string
	store *FileStore
}

func (c *conn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepared statements are not supported by the JSON SQL simulator")
}
func (*conn) Close() error { return nil }
func (*conn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported by the JSON SQL simulator")
}
func (*conn) Ping(ctx context.Context) error { return ctx.Err() }

func patterns(table string) (insert, get, list, update, del *regexp.Regexp) {
	t := regexp.QuoteMeta(table)
	return regexp.MustCompile(`(?is)^insert\s+into\s+` + t + `\s*\(\s*name\s*,\s*price\s*,\s*stock\s*\)\s*values\s*\(\s*\$1\s*,\s*\$2\s*,\s*\$3\s*\)\s*returning\s+(.+)$`), regexp.MustCompile(`(?is)^select\s+(.+?)\s+from\s+` + t + `\s+where\s+id\s*=\s*\$1$`), regexp.MustCompile(`(?is)^select\s+(.+?)\s+from\s+` + t + `\s+order\s+by\s+id\s+limit\s+\$1\s+offset\s+\$2$`), regexp.MustCompile(`(?is)^update\s+` + t + `\s+set\s+name\s*=\s*\$2\s*,\s*price\s*=\s*\$3\s*,\s*stock\s*=\s*\$4\s*,\s*updated_at\s*=\s*now\(\)\s+where\s+id\s*=\s*\$1\s+returning\s+(.+)$`), regexp.MustCompile(`(?is)^delete\s+from\s+` + t + `\s+where\s+id\s*=\s*\$1$`)
}
func clean(q string) string { return strings.TrimSuffix(strings.TrimSpace(q), ";") }
func values(args []driver.NamedValue) []any {
	v := make([]any, len(args))
	for i, a := range args {
		v[i] = a.Value
	}
	return v
}
func intArg(a []any, i int) (int64, error) {
	if i < 0 || i >= len(a) {
		return 0, fmt.Errorf("missing SQL argument $%d", i+1)
	}
	switch v := a[i].(type) {
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	default:
		return 0, fmt.Errorf("SQL argument $%d must be an integer", i+1)
	}
}
func input(a []any, base int) (Record, error) {
	if base < 0 || base >= len(a) {
		return Record{}, errors.New("missing name SQL argument")
	}
	name, ok := a[base].(string)
	if !ok {
		return Record{}, errors.New("name SQL argument must be text")
	}
	price, e := intArg(a, base+1)
	if e != nil {
		return Record{}, e
	}
	stock, e := intArg(a, base+2)
	if e != nil {
		return Record{}, e
	}
	return Record{Name: name, Price: price, Stock: int(stock)}, nil
}
func (c *conn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	q = clean(q)
	a := values(args)
	ins, get, list, upd, _ := patterns(c.table)
	if m := ins.FindStringSubmatch(q); m != nil {
		in, e := input(a, 0)
		if e != nil {
			return nil, e
		}
		r, e := c.store.Create(ctx, in)
		if e != nil {
			return nil, e
		}
		return makeRows(m[1], []Record{r})
	}
	if m := upd.FindStringSubmatch(q); m != nil {
		id, e := intArg(a, 0)
		if e != nil {
			return nil, e
		}
		in, e := input(a, 1)
		if e != nil {
			return nil, e
		}
		r, e := c.store.Update(ctx, id, in)
		if errors.Is(e, ErrNotFound) {
			return makeRows(m[1], nil)
		}
		if e != nil {
			return nil, e
		}
		return makeRows(m[1], []Record{r})
	}
	if m := get.FindStringSubmatch(q); m != nil {
		id, e := intArg(a, 0)
		if e != nil {
			return nil, e
		}
		r, e := c.store.Get(ctx, id)
		if errors.Is(e, ErrNotFound) {
			return makeRows(m[1], nil)
		}
		if e != nil {
			return nil, e
		}
		return makeRows(m[1], []Record{r})
	}
	if m := list.FindStringSubmatch(q); m != nil {
		limit, e := intArg(a, 0)
		if e != nil {
			return nil, e
		}
		offset, e := intArg(a, 1)
		if e != nil {
			return nil, e
		}
		rs, e := c.store.List(ctx, int(limit), int(offset))
		if e != nil {
			return nil, e
		}
		return makeRows(m[1], rs)
	}
	return nil, fmt.Errorf("SQL is outside the JSON simulator's supported subset: %s", q)
}
func (c *conn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	q = clean(q)
	_, _, _, _, del := patterns(c.table)
	if !del.MatchString(q) {
		return nil, fmt.Errorf("SQL is outside the JSON simulator's supported subset: %s", q)
	}
	id, e := intArg(values(args), 0)
	if e != nil {
		return nil, e
	}
	e = c.store.Delete(ctx, id)
	if errors.Is(e, ErrNotFound) {
		return result(0), nil
	}
	if e != nil {
		return nil, e
	}
	return result(1), nil
}
func makeRows(projection string, records []Record) (driver.Rows, error) {
	var cols []string
	for _, c := range strings.Split(projection, ",") {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == "*" {
			cols = []string{"id", "name", "price", "stock", "created_at", "updated_at"}
			break
		}
		if c != "id" && c != "name" && c != "price" && c != "stock" && c != "created_at" && c != "updated_at" {
			return nil, fmt.Errorf("unsupported column %q", c)
		}
		cols = append(cols, c)
	}
	r := &rows{columns: cols}
	for _, item := range records {
		row := make([]driver.Value, len(cols))
		for i, c := range cols {
			switch c {
			case "id":
				row[i] = item.ID
			case "name":
				row[i] = item.Name
			case "price":
				row[i] = item.Price
			case "stock":
				row[i] = int64(item.Stock)
			case "created_at":
				row[i] = item.CreatedAt
			case "updated_at":
				row[i] = item.UpdatedAt
			}
		}
		r.values = append(r.values, row)
	}
	return r, nil
}

type rows struct {
	columns []string
	values  [][]driver.Value
	next    int
}

func (r *rows) Columns() []string { return r.columns }
func (*rows) Close() error        { return nil }
func (r *rows) Next(dst []driver.Value) error {
	if r.next >= len(r.values) {
		return io.EOF
	}
	copy(dst, r.values[r.next])
	r.next++
	return nil
}

type result int64

func (r result) LastInsertId() (int64, error) { return int64(r), nil }
func (r result) RowsAffected() (int64, error) { return int64(r), nil }

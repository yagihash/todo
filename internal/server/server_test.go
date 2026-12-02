package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yagihash/todo/internal/todo"
)

const token = "s3cret"

func setup(t *testing.T) (http.Handler, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todos.json")
	return New(path, token), path
}

func do(h http.Handler, method, target, body string, mod ...func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = "localhost:8080"
	r.Header.Set("Authorization", "Bearer "+token)
	for _, m := range mod {
		m(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func wantStatus(t *testing.T, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("status = %d, want %d; body %s", w.Code, code, w.Body)
	}
	if code != http.StatusNoContent {
		if ct := w.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q", ct)
		}
	}
}

func decodeTask(t *testing.T, w *httptest.ResponseRecorder) todo.Task {
	t.Helper()
	var task todo.Task
	if err := json.Unmarshal(w.Body.Bytes(), &task); err != nil {
		t.Fatalf("bad task JSON %q: %v", w.Body, err)
	}
	return task
}

func TestRoutes(t *testing.T) {
	h, path := setup(t)

	w := do(h, "GET", "/tasks", "")
	wantStatus(t, w, 200)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("empty list = %q, want []", w.Body)
	}

	w = do(h, "POST", "/tasks", `{"text":" buy milk "}`)
	wantStatus(t, w, 201)
	if got := decodeTask(t, w); got.ID != 1 || got.Text != "buy milk" || got.Done {
		t.Errorf("created = %+v", got)
	}
	wantStatus(t, do(h, "POST", "/tasks", `{"text":"second"}`), 201)

	w = do(h, "GET", "/tasks", "")
	wantStatus(t, w, 200)
	var list []todo.Task
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list) != 2 || list[0].Text != "buy milk" || list[1].Text != "second" {
		t.Errorf("list = %s (%v)", w.Body, err)
	}

	w = do(h, "PATCH", "/tasks/1", `{"done":true}`)
	wantStatus(t, w, 200)
	if got := decodeTask(t, w); !got.Done || got.Text != "buy milk" {
		t.Errorf("patched = %+v", got)
	}
	w = do(h, "PATCH", "/tasks/1", `{"text":"buy oat milk","done":false}`)
	wantStatus(t, w, 200)
	if got := decodeTask(t, w); got.Done || got.Text != "buy oat milk" {
		t.Errorf("patched = %+v", got)
	}

	w = do(h, "DELETE", "/tasks/1", "")
	wantStatus(t, w, 204)
	if w.Body.Len() != 0 {
		t.Errorf("204 body = %q", w.Body)
	}
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if ts := l.Tasks(); len(ts) != 1 || ts[0].ID != 2 {
		t.Errorf("tasks = %+v", ts)
	}
	if tr := l.Trash(); len(tr) != 1 || tr[0].ID != 1 {
		t.Errorf("trash = %+v, want task 1", tr)
	}
}

func TestErrors(t *testing.T) {
	h, path := setup(t)
	wantStatus(t, do(h, "POST", "/tasks", `{"text":"a"}`), 201)
	before, _ := todo.Load(path)

	long := `{"text":"` + strings.Repeat("x", todo.MaxTextLen+1) + `"}`
	big := `{"text":"` + strings.Repeat("x", MaxBody) + `"}`
	tests := []struct {
		name, method, target, body string
		want                       int
	}{
		{"empty text", "POST", "/tasks", `{"text":"  "}`, 400},
		{"long text", "POST", "/tasks", long, 400},
		{"missing text", "POST", "/tasks", `{}`, 400},
		{"unknown field", "POST", "/tasks", `{"text":"a","x":1}`, 400},
		{"array body", "POST", "/tasks", `[{"text":"a"}]`, 400},
		{"null body", "POST", "/tasks", `null`, 400},
		{"no body", "POST", "/tasks", ``, 400},
		{"trailing data", "POST", "/tasks", `{"text":"a"} {}`, 400},
		{"wrong type", "POST", "/tasks", `{"text":1}`, 400},
		{"too big", "POST", "/tasks", big, 413},
		{"patch nothing", "PATCH", "/tasks/1", `{}`, 400},
		{"patch id in body", "PATCH", "/tasks/1", `{"id":3}`, 400},
		{"patch bad text", "PATCH", "/tasks/1", `{"text":""}`, 400},
		{"patch bad done", "PATCH", "/tasks/1", `{"done":"yes"}`, 400},
		{"patch unknown id", "PATCH", "/tasks/9", `{"done":true}`, 404},
		{"delete unknown id", "DELETE", "/tasks/9", ``, 404},
		{"id not a number", "DELETE", "/tasks/abc", ``, 404},
		{"id zero", "DELETE", "/tasks/0", ``, 404},
		{"id plus", "DELETE", "/tasks/+1", ``, 404},
		{"unknown path", "GET", "/nope", ``, 404},
		{"trailing slash", "GET", "/tasks/", ``, 404},
		{"prefix only", "GET", "/tasksx", ``, 404},
		{"nested", "DELETE", "/tasks/1/x", ``, 404},
		{"PUT tasks", "PUT", "/tasks", ``, 405},
		{"DELETE tasks", "DELETE", "/tasks", ``, 405},
		{"GET one", "GET", "/tasks/1", ``, 405},
		{"POST one", "POST", "/tasks/1", `{}`, 405},
		{"options", "OPTIONS", "/tasks", ``, 405},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := do(h, tt.method, tt.target, tt.body)
			wantStatus(t, w, tt.want)
			var e map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || e["error"] == "" {
				t.Errorf("body %q is not an error object", w.Body)
			}
			if w.Code == 405 && w.Header().Get("Allow") == "" {
				t.Error("405 without Allow")
			}
		})
	}
	after, _ := todo.Load(path)
	if a, b := after.Tasks(), before.Tasks(); len(a) != 1 || a[0].ID != b[0].ID || a[0].Text != b[0].Text {
		t.Errorf("rejected requests changed the file: %+v", a)
	}
}

func TestPatchIsAtomic(t *testing.T) {
	h, path := setup(t)
	wantStatus(t, do(h, "POST", "/tasks", `{"text":"a"}`), 201)
	wantStatus(t, do(h, "PATCH", "/tasks/1", `{"text":"b","done":"x"}`), 400)
	l, _ := todo.Load(path)
	if got := l.Tasks()[0]; got.Text != "a" || got.Done {
		t.Errorf("task = %+v", got)
	}
}

func TestAuth(t *testing.T) {
	h, path := setup(t)
	for name, mod := range map[string]func(*http.Request){
		"none":      func(r *http.Request) { r.Header.Del("Authorization") },
		"wrong":     func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") },
		"prefix":    func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token[:3]) },
		"longer":    func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token+"x") },
		"basic":     func(r *http.Request) { r.Header.Set("Authorization", "Basic "+token) },
		"bare":      func(r *http.Request) { r.Header.Set("Authorization", token) },
		"empty":     func(r *http.Request) { r.Header.Set("Authorization", "Bearer ") },
		"in query":  func(r *http.Request) { r.Header.Del("Authorization"); r.URL.RawQuery = "token=" + token },
		"lowercase": func(r *http.Request) { r.Header.Set("Authorization", "bearer "+token) },
	} {
		t.Run(name, func(t *testing.T) {
			wantStatus(t, do(h, "POST", "/tasks", `{"text":"a"}`, mod), 401)
			wantStatus(t, do(h, "GET", "/tasks", "", mod), 401)
		})
	}
	if _, err := todo.Load(path); err != nil {
		t.Fatal(err)
	}
	l, _ := todo.Load(path)
	if len(l.Tasks()) != 0 {
		t.Error("an unauthorized request changed the file")
	}

	// An empty token lets nobody in, not even an empty bearer.
	h0 := New(path, "")
	wantStatus(t, do(h0, "GET", "/tasks", "", func(r *http.Request) { r.Header.Set("Authorization", "Bearer ") }), 401)
	wantStatus(t, do(h0, "GET", "/tasks", ""), 401)
}

func TestHost(t *testing.T) {
	h, path := setup(t)
	for host, want := range map[string]int{
		"localhost":         200,
		"localhost:1234":    200,
		"LocalHost:1234":    200,
		"127.0.0.1":         200,
		"127.0.0.1:8080":    200,
		"[::1]":             200,
		"[::1]:8080":        200,
		"example.com":       403,
		"example.com:8080":  403,
		"localhost.evil.io": 403,
		"127.0.0.1.evil.io": 403,
		"10.0.0.1":          403,
		"[::2]:80":          403,
		"":                  403,
	} {
		w := do(h, "GET", "/tasks", "", func(r *http.Request) { r.Host = host })
		if w.Code != want {
			t.Errorf("Host %q: status %d, want %d", host, w.Code, want)
		}
	}
	w := do(h, "POST", "/tasks", `{"text":"a"}`, func(r *http.Request) { r.Host = "evil.example" })
	wantStatus(t, w, 403)
	if l, _ := todo.Load(path); len(l.Tasks()) != 0 {
		t.Error("a request with a bad Host changed the file")
	}
	// The Host check comes before the token check.
	w = do(h, "GET", "/tasks", "", func(r *http.Request) { r.Host = "evil.example"; r.Header.Del("Authorization") })
	wantStatus(t, w, 403)
}

func TestNoCORS(t *testing.T) {
	h, _ := setup(t)
	pre := func(r *http.Request) {
		r.Header.Set("Origin", "http://evil.example")
		r.Header.Set("Access-Control-Request-Method", "POST")
	}
	for _, w := range []*httptest.ResponseRecorder{
		do(h, "OPTIONS", "/tasks", "", pre),
		do(h, "OPTIONS", "/tasks", "", pre, func(r *http.Request) { r.Header.Del("Authorization") }),
		do(h, "GET", "/tasks", "", pre),
	} {
		for k := range w.Header() {
			if strings.HasPrefix(k, "Access-Control-") {
				t.Errorf("header %s sent", k)
			}
		}
	}
	wantStatus(t, do(h, "OPTIONS", "/tasks", "", pre, func(r *http.Request) { r.Header.Del("Authorization") }), 405)
}

func TestLockTimeout(t *testing.T) {
	h, path := setup(t)
	old := todo.LockTimeout
	todo.LockTimeout = 50 * time.Millisecond
	defer func() { todo.LockTimeout = old }()

	held, release := make(chan struct{}), make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		todo.Update(path, func(*todo.List) error { close(held); <-release; return nil })
	}()
	<-held
	w := do(h, "POST", "/tasks", `{"text":"a"}`)
	close(release)
	<-done
	wantStatus(t, w, 503)
	if strings.Contains(w.Body.String(), path) {
		t.Error("error leaks the path")
	}
}

func TestInvalidFile(t *testing.T) {
	h, path := setup(t)
	if err := writeFile(path, "not json"); err != nil {
		t.Fatal(err)
	}
	w := do(h, "GET", "/tasks", "")
	wantStatus(t, w, 500)
	if strings.Contains(w.Body.String(), path) {
		t.Error("error leaks the path")
	}
}

func TestConcurrentWithDirectUpdates(t *testing.T) {
	h, path := setup(t)
	const n = 25
	var wg sync.WaitGroup
	errs := make(chan string, 2*n)
	for i := range n {
		wg.Add(2)
		go func() {
			defer wg.Done()
			w := do(h, "POST", "/tasks", `{"text":"http `+strconv.Itoa(i)+`"}`)
			if w.Code != 201 {
				errs <- "http: " + strconv.Itoa(w.Code) + " " + w.Body.String()
			}
		}()
		go func() {
			defer wg.Done()
			err := todo.Update(path, func(l *todo.List) error {
				_, err := l.Add("direct " + strconv.Itoa(i))
				return err
			})
			if err != nil {
				errs <- "direct: " + err.Error()
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, task := range l.Tasks() {
		seen[task.Text] = true
	}
	if len(l.Tasks()) != 2*n || len(seen) != 2*n {
		t.Errorf("%d tasks (%d distinct), want %d", len(l.Tasks()), len(seen), 2*n)
	}
}

func writeFile(path, s string) error { return os.WriteFile(path, []byte(s), 0o600) }

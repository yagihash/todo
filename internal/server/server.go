// Package server is the local HTTP API over one todo file. New returns an
// http.Handler; it does not listen on a port or make the token.
//
// Routes (JSON in and out):
//
//	GET    /tasks       200, an array of the tasks in list order
//	POST   /tasks       body {"text": ...}; 201 and the new task
//	PATCH  /tasks/{id}  body with "text" and/or "done"; 200 and the task
//	DELETE /tasks/{id}  moves the task to the trash; 204
//
// Every change goes through todo.Update, so it takes the file lock; reads use
// todo.Load. Checks run in this order: a Host that is not a loopback name or
// address gets 403 (DNS rebinding); OPTIONS gets 405 (no CORS is offered); a
// missing or wrong "Authorization: Bearer <token>" gets 401, compared in
// constant time; then the route. Request bodies are limited to 64 KiB (413)
// and must be one JSON object with only the known fields (400).
//
// Errors are {"error": "..."} with a status: 400 bad input, including text
// that todo rejects; 404 unknown id or path; 405 wrong method; 409 when the
// list has no task ID left; 503 when the lock was not free within
// todo.LockTimeout (a retry later may work); 500 for anything else.
package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/yagihash/todo/internal/todo"
)

// MaxBody is the largest request body the handler reads.
const MaxBody = 64 << 10

type handler struct {
	path      string
	tokenHash [sha256.Size]byte
	noToken   bool
}

// New returns the handler for the todo file at path. Requests must carry
// token as a Bearer token; an empty token lets no request in.
func New(path, token string) http.Handler {
	return &handler{path: path, tokenHash: sha256.Sum256([]byte(token)), noToken: token == ""}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !loopbackHost(r.Host) {
		writeError(w, http.StatusForbidden, "forbidden host")
		return
	}
	if r.Method == http.MethodOptions {
		w.Header().Set("Allow", "GET, POST, PATCH, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.authorized(r) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	switch rest, ok := strings.CutPrefix(r.URL.Path, "/tasks"); {
	case !ok:
		writeError(w, http.StatusNotFound, "not found")
	case rest == "":
		switch r.Method {
		case http.MethodGet:
			h.list(w)
		case http.MethodPost:
			h.add(w, r)
		default:
			methodNotAllowed(w, "GET, POST")
		}
	case rest[0] == '/':
		id, ok := parseID(rest[1:])
		if !ok {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		switch r.Method {
		case http.MethodPatch:
			h.patch(w, r, id)
		case http.MethodDelete:
			h.remove(w, id)
		default:
			methodNotAllowed(w, "PATCH, DELETE")
		}
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (h *handler) authorized(r *http.Request) bool {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || h.noToken {
		return false
	}
	sum := sha256.Sum256([]byte(got))
	return subtle.ConstantTimeCompare(sum[:], h.tokenHash[:]) == 1
}

// loopbackHost reports whether the Host header names this machine: localhost,
// 127.0.0.1 or [::1], with or without a port.
func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func parseID(s string) (int, bool) {
	id, err := strconv.Atoi(s)
	if err != nil || id < 1 || strconv.Itoa(id) != s {
		return 0, false
	}
	return id, true
}

func (h *handler) list(w http.ResponseWriter) {
	l, err := todo.Load(h.path)
	if err != nil {
		fail(w, err)
		return
	}
	tasks := l.Tasks()
	if tasks == nil {
		tasks = []todo.Task{}
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (h *handler) add(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text *string `json:"text"`
	}
	if !readBody(w, r, &req) {
		return
	}
	if req.Text == nil {
		writeError(w, http.StatusBadRequest, `"text" is required`)
		return
	}
	var t todo.Task
	err := todo.Update(h.path, func(l *todo.List) (err error) {
		t, err = l.Add(*req.Text)
		return err
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (h *handler) patch(w http.ResponseWriter, r *http.Request, id int) {
	var req struct {
		Text *string `json:"text"`
		Done *bool   `json:"done"`
	}
	if !readBody(w, r, &req) {
		return
	}
	if req.Text == nil && req.Done == nil {
		writeError(w, http.StatusBadRequest, `give "text" or "done"`)
		return
	}
	var t todo.Task
	// Both changes are made on one list and saved together or not at all.
	err := todo.Update(h.path, func(l *todo.List) (err error) {
		if req.Text != nil {
			if t, err = l.Edit(id, *req.Text); err != nil {
				return err
			}
		}
		if req.Done != nil {
			if t, err = l.SetDone(id, *req.Done); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handler) remove(w http.ResponseWriter, id int) {
	err := todo.Update(h.path, func(l *todo.List) error {
		_, err := l.Remove(id)
		return err
	})
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readBody decodes the body, which must be one JSON object with only the
// fields of v, into v. On failure it has written the error and returns false.
func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("body is larger than %d bytes", MaxBody))
		} else {
			writeError(w, http.StatusBadRequest, "cannot read the body")
		}
		return false
	}
	if t := strings.TrimLeft(string(data), " \t\r\n"); !strings.HasPrefix(t, "{") {
		writeError(w, http.StatusBadRequest, "body must be a JSON object")
		return false
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	if _, err := dec.Token(); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON body: data after the object")
		return false
	}
	return true
}

func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

// fail writes the status for an error of the todo package.
func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, todo.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, todo.ErrEmptyText), errors.Is(err, todo.ErrTextTooLong):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, todo.ErrFull):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, todo.ErrLocked):
		writeError(w, http.StatusServiceUnavailable, "the todo file is busy, try again")
	default:
		// Do not leak file paths to the client.
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

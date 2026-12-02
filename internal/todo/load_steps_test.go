package todo

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestParseFile(t *testing.T) {
	tests := []struct {
		name        string
		data        string
		want        fileData
		current     bool
		wantErr     bool
		wantInvalid bool
	}{
		{name: "old format", data: ` [{"id":3,"text":"a"}]`, want: fileData{Tasks: []Task{{ID: 3, Text: "a"}}}},
		{name: "current format", data: "\n{\"next_id\":5,\"tasks\":[{\"id\":3,\"text\":\"a\"}]}", want: fileData{NextID: 5, Tasks: []Task{{ID: 3, Text: "a"}}}, current: true},
		{name: "empty object", data: `{}`, current: true},
		{name: "empty file", data: ``, wantErr: true},
		{name: "white space only", data: " \n", wantErr: true},
		{name: "broken array", data: `[{"id":`, wantErr: true},
		{name: "broken object", data: `{"next_id":`, wantErr: true},
		{name: "wrong type in array", data: `[1]`, wantErr: true},
		{name: "string", data: `"x"`, wantErr: true, wantInvalid: true},
		{name: "number", data: `7`, wantErr: true, wantInvalid: true},
		{name: "null", data: `null`, wantErr: true, wantInvalid: true},
		{name: "not JSON", data: `hello`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, current, err := parseFile("f.json", []byte(tt.data))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error: %v", err, tt.wantErr)
			}
			if errors.Is(err, ErrInvalidFile) != tt.wantInvalid {
				t.Fatalf("errors.Is(err, ErrInvalidFile) = %v, want %v (%v)", !tt.wantInvalid, tt.wantInvalid, err)
			}
			if err != nil {
				return
			}
			if current != tt.current || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, %v; want %+v, %v", got, current, tt.want, tt.current)
			}
		})
	}
	// Not-JSON errors are the ones encoding/json reports.
	_, _, err := parseFile("f.json", []byte("hello"))
	var se *json.SyntaxError
	if !errors.As(err, &se) {
		t.Errorf("err = %v, want a *json.SyntaxError", err)
	}
}

func TestCheckTasks(t *testing.T) {
	tests := []struct {
		name    string
		tasks   []Task
		want    int
		wantErr bool
	}{
		{name: "none", tasks: nil, want: 0},
		{name: "out of order", tasks: []Task{{ID: 4}, {ID: 1}, {ID: 9}}, want: 9},
		{name: "zero", tasks: []Task{{ID: 1}, {ID: 0}}, wantErr: true},
		{name: "negative", tasks: []Task{{ID: -2}}, wantErr: true},
		{name: "duplicate", tasks: []Task{{ID: 2}, {ID: 3}, {ID: 2}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := checkTasks("f.json", "", tt.tasks)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error: %v", err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, ErrInvalidFile) {
				t.Errorf("err = %v, want ErrInvalidFile", err)
			}
			if got != tt.want {
				t.Errorf("max ID = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCounterFor(t *testing.T) {
	tests := []struct {
		name         string
		nextID, maxI int
		want         int
		wantErr      bool
	}{
		{name: "empty list", nextID: 1, maxI: 0, want: 0},
		{name: "gap", nextID: 10, maxI: 4, want: 9},
		{name: "just above", nextID: 5, maxI: 4, want: 4},
		{name: "equal", nextID: 4, maxI: 4, wantErr: true},
		{name: "below", nextID: 2, maxI: 4, wantErr: true},
		{name: "zero", nextID: 0, maxI: 0, wantErr: true},
		{name: "negative", nextID: -1, maxI: 0, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := counterFor("f.json", tt.nextID, tt.maxI)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error: %v", err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, ErrInvalidFile) {
				t.Errorf("err = %v, want ErrInvalidFile", err)
			}
			if got != tt.want {
				t.Errorf("counter = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestIndex(t *testing.T) {
	l := &List{tasks: []Task{{ID: 7}, {ID: 2}}}
	if i, ok := l.index(2); !ok || i != 1 {
		t.Errorf("index(2) = %d, %v; want 1, true", i, ok)
	}
	if i, ok := l.index(5); ok || i != -1 {
		t.Errorf("index(5) = %d, %v; want -1, false", i, ok)
	}
}

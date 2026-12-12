// Package bridge carries one JSON object per line over the parent's private pipes.
package bridge

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sync"
)

type Request struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type Writer struct {
	mu  sync.Mutex
	out *json.Encoder
}

func New(out io.Writer) *Writer { return &Writer{out: json.NewEncoder(out)} }
func (w *Writer) send(v any) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.out.Encode(v)
}
func (w *Writer) Event(event string, data any) error {
	return w.send(map[string]any{"event": event, "data": data})
}

var Invalid = errors.New("Invalid music request.")

func Decode(raw []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		return Invalid
	}
	return nil
}

func (w *Writer) Serve(in io.Reader, handle func(Request) (any, error)) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		var req Request
		var data any
		err := Decode(scanner.Bytes(), &req)
		if err == nil && req.ID != 0 && req.Method != "" {
			if len(req.Params) == 0 {
				req.Params = json.RawMessage("{}")
			}
			if req.Params[0] != '{' {
				err = Invalid
			} else if req.Method == "shutdown" {
				if Decode(req.Params, &struct{}{}) == nil {
					return w.send(map[string]any{"id": req.ID, "result": true})
				}
				err = Invalid
			} else {
				data, err = handle(req)
			}
		} else {
			err = Invalid
		}
		response := map[string]any{"id": req.ID}
		switch {
		case err == nil:
			response["result"] = data
		case errors.Is(err, Invalid):
			response["error"] = Invalid.Error()
		default:
			response["error"] = "The music provider could not complete this request."
		}
		if err := w.send(response); err != nil {
			return err
		}
	}
	return scanner.Err()
}

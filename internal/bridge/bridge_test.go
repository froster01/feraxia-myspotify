package bridge

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// A bad request must not break correlation or expose provider diagnostics.
func TestMalformedInput(t *testing.T) {
	var out bytes.Buffer
	err := New(&out).Serve(strings.NewReader("junk\n"+`{"id":1,"method":"search","token":"private"}
{"id":2,"method":"search"}
{"id":3,"method":"shutdown"}
{"id":4,"method":"search"}`), func(req Request) (any, error) {
		if req.ID != 2 {
			t.Fatal(req.ID)
		}
		return nil, errors.New("private")
	})
	if err != nil || strings.Contains(out.String(), "private") || strings.Count(out.String(), "\n") != 4 || !strings.Contains(out.String(), `"id":2`) || !strings.Contains(out.String(), `"result":true`) {
		t.Fatal(out.String(), err)
	}
}

// Reject a second JSON value smuggled into a frame.
func TestTrailingJSON(t *testing.T) {
	if Decode([]byte("{}{}"), &Request{}) == nil {
		t.Fatal("accepted trailing data")
	}
}

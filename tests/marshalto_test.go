package test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/opencost/bingen/tests/container"
	"github.com/opencost/bingen/tests/shape"
	"github.com/opencost/bingen/tests/sttable"
)

var errWriteFailed = errors.New("write failed")

// limitedWriter accepts limit bytes, then fails every write.
type limitedWriter struct {
	limit int
}

func (lw *limitedWriter) Write(p []byte) (int, error) {
	if len(p) > lw.limit {
		n := lw.limit
		lw.limit = 0
		return n, errWriteFailed
	}
	lw.limit -= len(p)
	return len(p), nil
}

// TestMarshalBinaryTo_WriteError asserts that a write failure at any point of
// the payload is returned, with and without a string table. The payloads exceed
// the write buffer, so failures occur both mid-encode and on the final flush.
func TestMarshalBinaryTo_WriteError(t *testing.T) {
	var values []string
	for i := range 2000 {
		values = append(values, fmt.Sprintf("value-%d", i))
	}

	targets := map[string]interface{ MarshalBinaryTo(io.Writer) error }{
		"inline strings": &container.Container{Name: "box", Children: values, Value: 1.5},
		"string table":   &sttable.Doc{Title: "doc", Tags: values, Author: "ada"},
	}

	for name, target := range targets {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			if err := target.MarshalBinaryTo(&out); err != nil {
				t.Fatalf("MarshalBinaryTo: %v", err)
			}

			size := out.Len()
			for _, limit := range []int{0, 1, size / 2, size - 1} {
				if err := target.MarshalBinaryTo(&limitedWriter{limit: limit}); !errors.Is(err, errWriteFailed) {
					t.Errorf("writer failing after %d of %d bytes: err = %v, want %v", limit, size, err, errWriteFailed)
				}
			}

			if err := target.MarshalBinaryTo(&limitedWriter{limit: size}); err != nil {
				t.Errorf("writer with room for all %d bytes: %v", size, err)
			}
		})
	}
}

// notEncodable satisfies shape.Shape without a generated codec.
type notEncodable struct {
	shape.Shape
}

// TestMarshalBinaryTo_EncodeError asserts that an encoding failure is returned
// rather than being replaced by the result of flushing.
func TestMarshalBinaryTo_EncodeError(t *testing.T) {
	drawing := &shape.Drawing{Shapes: []shape.Shape{&notEncodable{}}}

	for _, limit := range []int{0, 1 << 20} {
		err := drawing.MarshalBinaryTo(&limitedWriter{limit: limit})
		if err == nil || errors.Is(err, errWriteFailed) {
			t.Errorf("writer limit %d: err = %v, want the encoding error", limit, err)
		}
	}
}

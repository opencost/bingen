package stream

import (
	"fmt"
	"iter"
	"math"
)

// BingenWriteStream writes the encoding of a type from a source S, which provides the type's
// fields by name and its slices and maps one element at a time. An instance of the type itself
// is never required.
type BingenWriteStream[S any] interface {
	// Stream encodes the source. If an error is returned, the destination may contain a partial
	// encoding. A write stream can only be used once.
	Stream(source *S) error
}

// SliceSource provides the elements of a slice field to a BingenWriteStream, one at a time.
type SliceSource[T any] struct {
	// Len is the exact number of elements All yields. It is encoded before the elements.
	Len int

	// All yields the elements. Each element is encoded before the next is requested and is not
	// retained, so the same value can be reused. A nil All encodes a nil slice.
	All iter.Seq[T]

	// Err, if set, is called once All finishes, and reports whether it finished because of an
	// error.
	Err func() error
}

// ForEach calls fn with each element, stopping at the first error. It returns an error if the
// number of elements is not exactly Len.
func (s SliceSource[T]) ForEach(fn func(T) error) error {
	var all iter.Seq2[T, struct{}]
	if s.All != nil {
		all = func(yield func(T, struct{}) bool) {
			for v := range s.All {
				if !yield(v, struct{}{}) {
					return
				}
			}
		}
	}

	return forEach(s.Len, all, s.Err, func(v T, _ struct{}) error {
		return fn(v)
	})
}

// MapSource provides the entries of a map field to a BingenWriteStream, one at a time.
type MapSource[K comparable, V any] struct {
	// Len is the exact number of entries All yields. It is encoded before the entries.
	Len int

	// All yields the entries, which must have unique keys. Each entry is encoded before the next
	// is requested and is not retained, so the same value can be reused. A nil All encodes a nil
	// map.
	All iter.Seq2[K, V]

	// Err, if set, is called once All finishes, and reports whether it finished because of an
	// error.
	Err func() error
}

// ForEach calls fn with each entry, stopping at the first error. It returns an error if the number
// of entries is not exactly Len.
func (s MapSource[K, V]) ForEach(fn func(K, V) error) error {
	return forEach(s.Len, s.All, s.Err, fn)
}

func forEach[K, V any](length int, all iter.Seq2[K, V], sourceErr func() error, fn func(K, V) error) error {
	// lengths are encoded as an int32
	if length < 0 || length > math.MaxInt32 {
		return fmt.Errorf("invalid length: %d", length)
	}

	count := 0
	if all != nil {
		for k, v := range all {
			if count == length {
				return fmt.Errorf("source yielded more than its length of %d", length)
			}
			if err := fn(k, v); err != nil {
				return err
			}
			count++
		}
	}

	if sourceErr != nil {
		if err := sourceErr(); err != nil {
			return err
		}
	}
	if count != length {
		return fmt.Errorf("source has a length of %d, but got %d", length, count)
	}
	return nil
}

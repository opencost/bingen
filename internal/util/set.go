package util

import (
	"iter"
	"maps"
)

// Set is a basic set data structure that leverages a map of empty structs internally
type Set[T comparable] struct {
	m map[T]struct{}
}

// NewSet creates a new set with a default capacity.
func NewSet[T comparable]() *Set[T] {
	return &Set[T]{
		m: make(map[T]struct{}),
	}
}

// NewSetWithCapacity creates a new set wtih the provided starting capacity
func NewSetWithCapacity[T comparable](cap int) *Set[T] {
	return &Set[T]{
		m: make(map[T]struct{}, cap),
	}
}

// NewSetFromSlice creates a new set with the contents set to the elements of the slice.
func NewSetFromSlice[T comparable](sl []T) *Set[T] {
	s := NewSetWithCapacity[T](len(sl))
	for _, i := range sl {
		s.Insert(i)
	}
	return s
}

// NewSetFromiter creates a new set with the contents set to the elements of the iterator.
func NewSetFromIter[T comparable](it iter.Seq[T]) *Set[T] {
	s := NewSet[T]()
	for i := range it {
		s.Insert(i)
	}
	return s
}

// Insert adds a new item, or overwrites the existing item if it hashes the same.
func (s *Set[T]) Insert(item T) {
	s.m[item] = struct{}{}
}

// Remove removes the item from the set.
func (s *Set[T]) Remove(item T) bool {
	_, ok := s.m[item]
	delete(s.m, item)
	return ok
}

// Has returns true if the set contains the item.
func (s *Set[T]) Has(item T) bool {
	_, ok := s.m[item]
	return ok
}

// Len returns the total number of elements in the set.
func (s *Set[T]) Len() int {
	return len(s.m)
}

// All returns an iterator over all of the items.
func (s *Set[T]) All() iter.Seq[T] {
	return maps.Keys(s.m)
}

// ToSlice returns a slice of all the items in the set.
func (s *Set[T]) ToSlice() []T {
	sl := make([]T, 0, len(s.m))
	for v := range s.m {
		sl = append(sl, v)
	}
	return sl
}

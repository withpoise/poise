package store

// Store keeps values.
//
// @implements req.demo.111111111111
type Store[T any] struct{}

// @implements req.demo.222222222222
func (store *Store[T]) Save(value T) {}

// @implements req.demo.333333333333
func Load() {}

/* @implements req.demo.444444444444 */
func (Plain) Name() string { return "" }

type Plain struct{}

// @implements req.demo.555555555555
func (plain (*Plain)) Paren() {}

// @implements req.demo.666666666666
func (pair Pair[K, V]) Keys() {}

type Pair[K comparable, V any] struct{}

/*
Multi-line block comment.
@implements req.demo.777777777777
*/
func Multi() {}

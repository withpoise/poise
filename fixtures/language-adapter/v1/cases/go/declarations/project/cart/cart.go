package cart

import "strings"

// Cart holds the items of one order.
type Cart struct {
	items []string
}

// Shopper is anything that can fill a cart.
type Shopper interface {
	Fill(cart *Cart)
}

type (
	// Item is one line of a cart.
	// @implements req.cart.1a2b3c4d5e6f Name the lines of a cart
	Item  string
	count int
)

// MaxItems caps a cart.
const MaxItems = 50

const (
	minItems, spare = 1, 2
)

var defaultCart = New()

var (
	ErrFull = errorText("full")
	_       = MaxItems
)

// New returns an empty cart.
func New() *Cart {
	return &Cart{}
}

// Add puts one item in the cart.
//
// @implements req.cart.2b3c4d5e6f7a
func (cart *Cart) Add(item string) {
	cart.items = append(cart.items, strings.TrimSpace(item))
}

func (cart Cart) size() int { return len(cart.items) }

func errorText(text string) error { return nil }

// Map keeps its values.
func Map[T any](values []T) []T { return values }

// Box holds one value.
type Box[T any] struct{ value T }

// @implements req.cart.3c4d5e6f7a8b Read a boxed value
func (box *Box[T]) Get() T { return box.value }

func init() {}

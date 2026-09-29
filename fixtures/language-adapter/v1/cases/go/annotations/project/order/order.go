package order

import "fmt"

// @implements req.order.1a2b3c4d5e6f Place an order
func Place() {}

/* @implements req.order.2b3c4d5e6f7a */
type Order struct{}

// Submit sends an order.
//
// @implements req.order.3c4d5e6f7a8b.1 Validate the basket
// @implements req.order.3c4d5e6f7a8b.2 Reserve the stock
func Submit() {
	total := 1 // @implements req.order.4d5e6f7a8b9c Inside a body
	fmt.Println(total)
}

// @implements req.order.5e6f7a8b9c0d Six blank lines are allowed






func Allowed() {}

// @implements req.order.6f7a8b9c0d1e Seven blank lines are too many







func TooFar() {}

var message = "// @implements req.order.7a8b9c0d1e2f in a string"

var raw = `
// @implements req.order.8b9c0d1e2f3a in a raw string
`

// @implements req.order.9c0d1e2f3a4b First @verifies scn.order.0d1e2f3a4b5c.unit Second on one line
func Both() {}

// @presents ui.order.1e2f3a4b5c6d is not a requested tag
// @implements	  req.order.2f3a4b5c6d7e   Spaces around the text   
func Spaced() {}

// @implements
// @implementsreq.order.3a4b5c6d7e8f
func NoText() {}

var (
	// @implements req.order.4b5c6d7e8f9a
	Grouped = 1
)

// @implements req.order.5c6d7e8f9a0b Before a group
var (
	First = 1
)

/*
Legacy explains the old flow.
@implements req.order.6d7e8f9a0b1c Multi-line block */
func Legacy() {}

var greeting = "héllo 👋" // @implements req.order.8f9a0b1c2d3e After multi-byte text

func Greet() {}

// @implements req.order.7e8f9a0b1c2d At the end of the file

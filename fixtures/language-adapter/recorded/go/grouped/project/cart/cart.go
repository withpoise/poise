package cart

// @implements req.demo.000000000001
var DefaultCart = New()

// @implements req.demo.000000000002
const Limit = 10

// @implements req.demo.000000000003
type Store interface {
	Save() error
}

const (
	Alpha = iota
	// @implements req.demo.000000000004
	Beta
)

// @implements req.demo.000000000005
type (
	First  int
	Second int
)

func New() int { return 0 }

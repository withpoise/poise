package cart

import "testing"

type suite struct{}

// @verifies scn.cart.4d5e6f7a8b9c.unit Add trims the item
func TestAdd(t *testing.T) {
	t.Run("trims spaces", func(t *testing.T) {})
}

// TestSize is a test too.
// @verifies scn.cart.5e6f7a8b9c0d.unit
func TestSize(t *testing.T) {}

func Test(t *testing.T) {}

// @verifies scn.cart.6f7a8b9c0d1e.unit A lowercase letter after Test is not a test
func Testlower(t *testing.T) {}

func TestBenchmarkParameter(b *testing.B) {}

func BenchmarkAdd(b *testing.B) {}

func (s suite) TestMethod(t *testing.T) {}

func TestGeneric[T any](t *testing.T) {}

func TestTwoParameters(t *testing.T, extra int) {}

func helper(t *testing.T) {}

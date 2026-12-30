package good

import (
	"log"
	"os"
	"runtime"
	"testing"

	"github.com/elastic/terraform-provider-elasticstack/internal/jsoncases/stubapi"
)

// Documented limits (not detected): non-address dereferences such as
// resp.JSON200.Items or *resp.JSON200, and other typed bodies (JSON201, ...)
// are not checked.

func returnGuard(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			return nil
		}
		return &resp.JSON200.Item
	}
}

func panicGuard(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			panic("nil body")
		}
		return &resp.JSON200.Item
	}
}

func osExitGuard(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			os.Exit(1)
		}
		return &resp.JSON200.Item
	}
}

func logFatalGuard(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			log.Fatalf("nil body")
		}
		return &resp.JSON200.Item
	}
}

func continueGuard(resps []*stubapi.Response) func() []*stubapi.Item {
	return func() []*stubapi.Item {
		var out []*stubapi.Item
		for _, resp := range resps {
			if resp.JSON200 == nil {
				continue
			}
			out = append(out, &resp.JSON200.Item)
		}
		return out
	}
}

func breakGuard(resps []*stubapi.Response) func() []*stubapi.Item {
	return func() []*stubapi.Item {
		var out []*stubapi.Item
		for _, resp := range resps {
			if resp.JSON200 == nil {
				break
			}
			out = append(out, &resp.JSON200.Item)
		}
		return out
	}
}

func nestedRetryWithGuardedInner(resp *stubapi.Response) func() func() *stubapi.Item {
	return func() func() *stubapi.Item {
		_ = resp
		return func() *stubapi.Item {
			if resp.JSON200 == nil {
				return nil
			}
			return &resp.JSON200.Item
		}
	}
}

func guardInEnclosingBlock(resp *stubapi.Response, cond bool) func() *stubapi.Item {
	return func() *stubapi.Item {
		if cond {
			if resp.JSON200 == nil {
				return nil
			}
			return &resp.JSON200.Item
		}
		return nil
	}
}

func insideNotNilBody(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 != nil {
			return &resp.JSON200.Item
		}
		return nil
	}
}

func nonAddressDereference(resp *stubapi.Response) func() []stubapi.Item {
	return func() []stubapi.Item {
		_ = *resp.JSON200
		return resp.JSON200.Items
	}
}

func otherTypedBody(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		return &resp.JSON201.Item
	}
}

// No enclosing function literal: out of scope.
func noClosure(resp *stubapi.Response) *stubapi.Item {
	return &resp.JSON200.Item
}

// gofmt strips parentheses around a whole if condition, so the parenthesised
// forms that survive formatting are the operands and the address expression.
func parenthesisedGuard(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if (resp.JSON200) == nil {
			return nil
		}
		return &resp.JSON200.Item
	}
}

func parenthesisedOperands(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if (resp.JSON200) == (nil) {
			return nil
		}
		return &(resp.JSON200.Item)
	}
}

func goexitGuard(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			runtime.Goexit()
		}
		return &resp.JSON200.Item
	}
}

func testingFatalGuard(t *testing.T, resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			t.Fatal("nil body")
		}
		return &resp.JSON200.Item
	}
}

// A shadowing variable that is itself guarded is fine.
func shadowedAndGuarded(resp *stubapi.Response, others []*stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		for _, resp := range others {
			if resp.JSON200 == nil {
				continue
			}
			return &resp.JSON200.Item
		}
		return nil
	}
}

func guardInCaseClause(resp *stubapi.Response, n int) func() *stubapi.Item {
	return func() *stubapi.Item {
		switch n {
		case 1:
			if resp.JSON200 == nil {
				return nil
			}
			return &resp.JSON200.Item
		}
		return nil
	}
}

func guardInCommClause(resp *stubapi.Response, ch chan int) func() *stubapi.Item {
	return func() *stubapi.Item {
		select {
		case <-ch:
			if resp.JSON200 == nil {
				return nil
			}
			return &resp.JSON200.Item
		}
	}
}

func nonPointerJSON200(resp *stubapi.ValueResponse) func() *stubapi.Item {
	return func() *stubapi.Item {
		return &resp.JSON200.Item
	}
}

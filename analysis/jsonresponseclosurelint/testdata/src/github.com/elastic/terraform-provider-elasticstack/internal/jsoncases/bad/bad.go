package bad

import (
	"log"

	"github.com/elastic/terraform-provider-elasticstack/internal/jsoncases/stubapi"
)

func unguarded(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
	}
}

func logOnly(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			log.Println("nil body")
		}
		return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
	}
}

func innerUnguardedInsideGuardedOuter(resp *stubapi.Response) func() func() *stubapi.Item {
	return func() func() *stubapi.Item {
		if resp.JSON200 == nil {
			return nil
		}
		return func() *stubapi.Item {
			return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
		}
	}
}

func gotoIsNotAnExit(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			goto done
		}
	done:
		return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
	}
}

func guardInUnrelatedBranch(resp *stubapi.Response, cond bool) func() *stubapi.Item {
	return func() *stubapi.Item {
		if cond {
			if resp.JSON200 == nil {
				return nil
			}
		}
		return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
	}
}

func orGuard(resp *stubapi.Response, x bool) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil || x {
			return nil
		}
		return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
	}
}

func elseExit(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 != nil {
			_ = resp
		} else {
			return nil
		}
		return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
	}
}

func guardOnlyInOuterClosure(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			return nil
		}
		inner := func() *stubapi.Item {
			return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
		}
		return inner()
	}
}

func differentExpr(a, b *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if a.JSON200 == nil {
			return nil
		}
		return &b.JSON200.Item // want `unguarded &b.JSON200.Item`
	}
}

func guardAfterUse(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		item := &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
		if resp.JSON200 == nil {
			return nil
		}
		return item
	}
}

func breakInSwitchIsNotLoopExit(resp *stubapi.Response, xs []int) func() *stubapi.Item {
	return func() *stubapi.Item {
		for range xs {
			switch {
			default:
				if resp.JSON200 == nil {
					break
				}
				return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
			}
		}
		return nil
	}
}

func guardedOnlyInElseBranch(x *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if x.JSON200 != nil {
			_ = x
		} else {
			return &x.JSON200.Item // want `unguarded &x.JSON200.Item`
		}
		return nil
	}
}

// The guard protects the outer resp; the loop variable is a different binding.
func shadowedLoopVariable(resp *stubapi.Response, others []*stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			return nil
		}
		for _, resp := range others {
			return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
		}
		return nil
	}
}

type fatalLogger struct{}

// Fatal returns, unlike log.Fatal.
func (fatalLogger) Fatal(...any) {}

func localLoggerFatalReturns(resp *stubapi.Response) func() *stubapi.Item {
	var log fatalLogger
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			log.Fatal("nil body")
		}
		return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
	}
}

func localPanicReturns(resp *stubapi.Response) func() *stubapi.Item {
	panic := func(string) {}
	return func() *stubapi.Item {
		if resp.JSON200 == nil {
			panic("nil body")
		}
		return &resp.JSON200.Item // want `unguarded &resp.JSON200.Item`
	}
}

func parenthesisedAddress(resp *stubapi.Response) func() *stubapi.Item {
	return func() *stubapi.Item {
		return &(resp.JSON200.Item) // want `unguarded &resp.JSON200.Item`
	}
}

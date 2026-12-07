package ts2goext

import (
	"context"
	"testing"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

func TestDispatchCommandInvokesRegisteredCallback(t *testing.T) {
	ctx := context.Background()
	s := &state{usage: map[string]any{}}
	withState(ctx, s)
	defer current.Delete(ctx)

	called := false
	handler := tsgo.Func(func(_ tsgo.Value, _ ...tsgo.Value) tsgo.Value {
		called = true
		return tsgo.Undefined
	})
	RegisterCommandHandler(tsgo.Literal("hello"), handler)
	s.commandName = "hello"
	DispatchCommand()

	if !called {
		t.Fatal("DispatchCommand did not invoke the registered Pi command callback")
	}
}

package tsgo

// Date exposes the closed Date.now helper to generated code. The clock is the
// runtime NowMillis facility, which hosts can replace for deterministic runs.
var Date = namespaceValue(map[string]Value{
	"now": Native(func(args ...Value) Value { return Number(NowMillis()) }),
})

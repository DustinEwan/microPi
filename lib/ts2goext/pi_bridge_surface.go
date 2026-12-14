// Host bridges for the footer/header surfaces the ts2go shim had to leave
// unsupported: ctx.ui.setFooter and ctx.ui.setHeader. Pi's JS API takes a
// component factory; the subprocess form of that factory is
// sdk.Context.SetFooterRenderer / SetHeaderRenderer (extensions/sdk/surface.go,
// "the subprocess form of the component factory Pi's ctx.ui.setFooter takes").
// The shim calls the factory on the JS side with the bridge's theme proxy (so
// theme.fg/bg inside a factory are styled), hands the resulting component to
// the bridge, and the bridge installs its render(width) as the surface
// renderer: the SDK renders at the host's width and again after every width
// change, as upstream's TUI does.
//
// The factory's tui and footerData arguments have no subprocess form (upstream
// passes live TUI objects that cannot cross the boundary), so the shim passes
// null for them; a factory that needs them fails loudly rather than rendering
// wrong. Passing undefined/null restores the built-in footer/header, as Pi's
// ctx.ui.setFooter(undefined) does.
package ts2goext

import (
	"github.com/DustinEwan/ts2go/runtime/tsgo"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// SetFooterRenderer implements __ts2goHost_setFooterRenderer: install the
// component ctx.ui.setFooter took. component is the factory's result (an
// object with render(width) and invalidate) or undefined to restore the
// built-in footer.
func SetFooterRenderer(component tsgo.Value) tsgo.Value {
	setSurfaceRenderer(component, false)
	return tsgo.Undefined
}

// SetHeaderRenderer implements __ts2goHost_setHeaderRenderer: install the
// component ctx.ui.setHeader took; undefined restores the built-in header.
func SetHeaderRenderer(component tsgo.Value) tsgo.Value {
	setSurfaceRenderer(component, true)
	return tsgo.Undefined
}

func setSurfaceRenderer(component tsgo.Value, header bool) {
	c, ok := currentContext()
	if !ok {
		tsgo.Throw(tsgo.Error(notInitializedError))
		return
	}
	label := "ui.setFooter"
	if header {
		label = "ui.setHeader"
	}
	if component.IsUndefined() || component.IsNull() {
		if err := setSurface(c, header, nil); err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
		}
		return
	}
	if component.Kind() != tsgo.KindObject {
		tsgo.Throw(tsgo.Error(label + " requires a component factory result with render(width)"))
		return
	}
	// The SDK renders the surface at the host's width and again after every
	// width change; bind the active context for the duration of a render call
	// so theme members inside the component are styled (ThemeCall reads the
	// bridge's active-context global).
	render := func(width int) []string {
		prevCtx, prevSet := currentContext()
		setActive(c)
		defer func() {
			if prevSet {
				setActive(prevCtx)
			} else {
				clearActive()
			}
		}()
		fn := tsgo.Get(component, tsgo.String("render"))
		if fn.Kind() != tsgo.KindFunction {
			tsgo.Throw(tsgo.Error(label + " component has no render(width)"))
			return nil
		}
		var (
			result   tsgo.Value
			throwMsg string
			threw    bool
		)
		tsgo.TryCatch(func() {
			result = tsgo.Call(fn, tsgo.Number(float64(width)))
		}, func(v tsgo.Value) {
			threw, throwMsg = true, jsErrorMessage(v)
		})
		if threw {
			tsgo.Throw(tsgo.Error(throwMsg))
		}
		return jsToStringSlice(result)
	}
	if err := setSurface(c, header, render); err != nil {
		tsgo.Throw(tsgo.Error(err.Error()))
	}
}

// setSurface installs render (or clears with nil) on the chosen surface.
func setSurface(c sdk.Context, header bool, render func(width int) []string) error {
	if header {
		return c.SetHeaderRenderer(render)
	}
	return c.SetFooterRenderer(render)
}
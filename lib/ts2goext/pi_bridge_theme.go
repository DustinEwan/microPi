// Host bridge for the theme proxy the message/entry renderers receive. The
// shim's __pi_unservedTheme members lower to __ts2goHost_themeCall, and this
// bridge renders them through the same extensions/sdk UITheme the Node
// runtime serves over the connection (extensions/sdk/ui_theme.go: Fg, Bg,
// Bold, Italic, Underline, Inverse, Strikethrough, GetFgAnsi, GetBgAnsi,
// Style). The theme is reachable because the host caches the palette per
// connection (host.go:1856) and pushes it with every state update
// (host.go:2031); render dispatch binds the context for the duration of the
// renderer call (dispatchRenderer in pi_renderers.go), so the active context
// this bridge reads is the renderer's own.
package ts2goext

import (
	"encoding/json"

	"github.com/DustinEwan/ts2go/runtime/tsgo"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// ThemeCall implements __ts2goHost_themeCall: render one theme-proxy member
// through the connection's cached palette. member names the member, a is its
// first argument (a color token, or the text), and b is its second argument
// (the text for fg/bg, or the JSON-encoded style options); one-argument
// members pass "" for b.
//
// Upstream fails loudly on a member or token it cannot serve ("Unknown theme
// color"), so this bridge throws the same way instead of returning an empty
// string: a styled renderer that silently lost its styling is the defect class
// this bridge exists to prevent.
func ThemeCall(member, a, b tsgo.Value) tsgo.Value {
	c, ok := currentContext()
	if !ok {
		tsgo.Throw(tsgo.Error(notInitializedError))
		return tsgo.Undefined
	}
	t := c.UITheme()
	switch txt(member) {
	case "fg":
		return strv(t.Fg(txt(a), txt(b)))
	case "bg":
		return strv(t.Bg(txt(a), txt(b)))
	case "bold":
		return strv(t.Bold(txt(a)))
	case "italic":
		return strv(t.Italic(txt(a)))
	case "underline":
		return strv(t.Underline(txt(a)))
	case "inverse":
		return strv(t.Inverse(txt(a)))
	case "strikethrough":
		return strv(t.Strikethrough(txt(a)))
	case "getFgAnsi":
		ansi, err := t.GetFgAnsi(txt(a))
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
			return tsgo.Undefined
		}
		return strv(ansi)
	case "getBgAnsi":
		ansi, err := t.GetBgAnsi(txt(a))
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
			return tsgo.Undefined
		}
		return strv(ansi)
	case "style":
		var opts struct {
			Bold          *bool   `json:"bold"`
			Dim           *bool   `json:"dim"`
			Italic        *bool   `json:"italic"`
			Underline     *bool   `json:"underline"`
			Inverse       *bool   `json:"inverse"`
			Strikethrough *bool   `json:"strikethrough"`
			Fg            *string `json:"fg"`
			Bg            *string `json:"bg"`
		}
		raw := txt(b)
		if raw != "" && raw != "null" && raw != "undefined" {
			if err := json.Unmarshal([]byte(raw), &opts); err != nil {
				tsgo.Throw(tsgo.Error("theme.style: options must be a JSON object: " + err.Error()))
				return tsgo.Undefined
			}
		}
		style := sdk.ThemeStyle{
			TextAttributes: sdk.TextAttributes{
				Bold:          opts.Bold != nil && *opts.Bold,
				Dim:           opts.Dim != nil && *opts.Dim,
				Italic:        opts.Italic != nil && *opts.Italic,
				Underline:     opts.Underline != nil && *opts.Underline,
				Inverse:       opts.Inverse != nil && *opts.Inverse,
				Strikethrough: opts.Strikethrough != nil && *opts.Strikethrough,
			},
		}
		if opts.Fg != nil {
			style.FgToken = *opts.Fg
		}
		if opts.Bg != nil {
			style.BgToken = *opts.Bg
		}
		out, err := t.Style(txt(a), style)
		if err != nil {
			tsgo.Throw(tsgo.Error(err.Error()))
			return tsgo.Undefined
		}
		return strv(out)
	default:
		tsgo.Throw(tsgo.Error("ts2go: theme member unsupported: " + txt(member)))
		return tsgo.Undefined
	}
}
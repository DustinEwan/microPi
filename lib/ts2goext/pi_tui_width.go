package ts2goext

// pi-tui text measurement host coverage.
//
// Extensions that render custom UI import truncateToWidth/visibleWidth from
// @earendil-works/pi-tui. The builder rewrites that specifier to the
// __pi_tui.ts stub, whose exports lower to the __ts2goHost_visibleWidth and
// __ts2goHost_truncateToWidth declarations implemented below. The Go side
// delegates to extensions/sdk/tui, the byte-for-byte port of pi-tui's utils
// (grapheme segmentation, ANSI state, wide characters), so measurements match
// the Node runtime exactly.

import (
	"github.com/DustinEwan/ts2go/runtime/tsgo"
	sdktui "github.com/MichaelKinsy/PiG/extensions/sdk/tui"
)

// VisibleWidth implements __ts2goHost_visibleWidth.
func VisibleWidth(text tsgo.Value) tsgo.Value {
	return tsgo.Number(float64(sdktui.VisibleWidth(txt(text))))
}

// TruncateToWidth implements __ts2goHost_truncateToWidth. The stub applies
// upstream's defaults ("..." ellipsis, no padding) before the call.
func TruncateToWidth(text, maxWidth, ellipsis, pad tsgo.Value) tsgo.Value {
	return strv(sdktui.TruncateToWidth(txt(text), int(num(maxWidth)), txt(ellipsis), pad.ToBoolean()))
}

// StripTerminalSequences implements __ts2goHost_stripTerminalSequences.
func StripTerminalSequences(text tsgo.Value) tsgo.Value {
	return strv(sdktui.StripTerminalSequences(txt(text)))
}
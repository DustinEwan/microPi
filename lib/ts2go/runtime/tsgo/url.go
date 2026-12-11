package tsgo

import (
	"strings"
)

// URL support. A URL is an ordinary tsgo Object whose parsed components are
// exposed as plain properties at construction time (ts2go rejects getters),
// plus toString/toJSON and a minimal searchParams object.

const urlHiddenKey = "@@ts2go-url"

type urlData struct {
	protocol string // includes trailing ":", e.g. "https:"
	username string
	password string
	host     string // hostname[:port]
	hostname string
	port     string
	pathname string
	search   string // "?a=b" or ""
	hash     string // "#frag" or ""
	query    string // raw query without "?"
}

func (u *urlData) href() string {
	var b strings.Builder
	b.WriteString(u.protocol)
	b.WriteString("//")
	if u.username != "" || u.password != "" {
		b.WriteString(u.username)
		if u.password != "" {
			b.WriteString(":")
			b.WriteString(u.password)
		}
		b.WriteString("@")
	}
	b.WriteString(u.host)
	b.WriteString(u.pathname)
	b.WriteString(u.search)
	b.WriteString(u.hash)
	return b.String()
}

func (u *urlData) origin() string {
	switch u.protocol {
	case "http:", "https:", "ws:", "wss:", "ftp:":
		return u.protocol + "//" + u.host
	}
	return "null"
}

// parseURL parses an absolute URL. Relative resolution against base handles
// absolute paths, query-only, and hash-only references; anything else fails
// closed.
func parseURL(input, base string) (*urlData, bool) {
	s := strings.TrimSpace(input)
	if base != "" {
		bu, ok := parseURL(base, "")
		if !ok {
			return nil, false
		}
		switch {
		case strings.HasPrefix(s, "//"):
			s = bu.protocol + s
		case strings.HasPrefix(s, "/"):
			s = bu.protocol + "//" + bu.host + s
		case strings.HasPrefix(s, "?") || strings.HasPrefix(s, "#"):
			s = bu.protocol + "//" + bu.host + bu.pathname + s
		case strings.Contains(s, "://"):
			// absolute; ignore base
		default:
			// last path segment replacement
			idx := strings.LastIndex(bu.pathname, "/")
			if idx < 0 {
				idx = 0
			}
			s = bu.protocol + "//" + bu.host + bu.pathname[:idx+1] + s
		}
	}
	u := &urlData{pathname: "/", query: ""}
	// scheme
	colon := strings.Index(s, ":")
	if colon <= 0 {
		return nil, false
	}
	scheme := strings.ToLower(s[:colon])
	if scheme == "" {
		return nil, false
	}
	u.protocol = scheme + ":"
	s = s[colon+1:]
	// authority
	if strings.HasPrefix(s, "//") {
		s = s[2:]
		authEnd := len(s)
		for _, stop := range []string{"/", "?", "#"} {
			if i := strings.Index(s, stop); i >= 0 && i < authEnd {
				authEnd = i
			}
		}
		auth := s[:authEnd]
		s = s[authEnd:]
		if at := strings.LastIndex(auth, "@"); at >= 0 {
			userInfo := auth[:at]
			auth = auth[at+1:]
			if cp := strings.Index(userInfo, ":"); cp >= 0 {
				u.username = userInfo[:cp]
				u.password = userInfo[cp+1:]
			} else {
				u.username = userInfo
			}
		}
		// IPv6 literal or host:port
		if strings.HasPrefix(auth, "[") {
			if end := strings.Index(auth, "]"); end >= 0 {
				u.hostname = auth[:end+1]
				rest := auth[end+1:]
				if strings.HasPrefix(rest, ":") {
					u.port = rest[1:]
					u.host = u.hostname + ":" + u.port
				} else {
					u.host = u.hostname
				}
			} else {
				return nil, false
			}
		} else if cp := strings.LastIndex(auth, ":"); cp >= 0 {
			u.hostname = auth[:cp]
			u.port = auth[cp+1:]
			u.host = auth
		} else {
			u.hostname = auth
			u.host = auth
		}
		if u.hostname == "" {
			return nil, false
		}
	}
	// fragment
	if h := strings.Index(s, "#"); h >= 0 {
		u.hash = s[h:]
		s = s[:h]
	}
	// query
	if q := strings.Index(s, "?"); q >= 0 {
		u.query = s[q+1:]
		u.search = s[q:]
		s = s[:q]
	}
	if s != "" {
		u.pathname = s
	}
	return u, true
}

// NewURL implements new URL(input[, base]). Parse failures throw a TypeError,
// matching the WHATWG behaviour corpus extensions rely on.
func NewURL(args ...Value) Value {
	input := Arg(args, 0).GoString()
	base := ""
	if len(args) > 1 && !Arg(args, 1).IsUndefined() && !Arg(args, 1).IsNull() {
		base = Arg(args, 1).GoString()
	}
	u, ok := parseURL(input, base)
	if !ok {
		Throw(TypeError("Invalid URL: " + input))
		return Undefined
	}
	obj := NewObject()
	obj.object.setHidden(urlHiddenKey, u)
	Set(obj, String("href"), String(u.href()))
	Set(obj, String("protocol"), String(u.protocol))
	Set(obj, String("username"), String(u.username))
	Set(obj, String("password"), String(u.password))
	Set(obj, String("host"), String(u.host))
	Set(obj, String("hostname"), String(u.hostname))
	Set(obj, String("port"), String(u.port))
	Set(obj, String("pathname"), String(u.pathname))
	Set(obj, String("search"), String(u.search))
	Set(obj, String("hash"), String(u.hash))
	Set(obj, String("origin"), String(u.origin()))
	Set(obj, String("toString"), Native(func(_ ...Value) Value { return String(u.href()) }))
	Set(obj, String("toJSON"), Native(func(_ ...Value) Value { return String(u.href()) }))
	Set(obj, String("searchParams"), newURLSearchParams(u))
	return obj
}

// IsURL reports whether v is a tsgo URL.
func IsURL(v Value) bool {
	if v.kind != KindObject || v.object == nil {
		return false
	}
	_, ok := v.object.hiddenValue(urlHiddenKey)
	return ok
}

// --- URLSearchParams (minimal) ---------------------------------------------

const uspHiddenKey = "@@ts2go-url-search-params"

type uspEntry struct{ key, value string }

func parseQuery(q string) []uspEntry {
	var out []uspEntry
	if q == "" {
		return out
	}
	for _, part := range strings.Split(q, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		out = append(out, uspEntry{key: k, value: v})
	}
	return out
}

func newURLSearchParams(u *urlData) Value {
	obj := NewObject()
	entries := parseQuery(u.query)
	obj.object.setHidden(uspHiddenKey, entries)
	find := func() Value {
		return Native(func(args ...Value) Value {
			want := Arg(args, 0).GoString()
			for _, e := range entries {
				if e.key == want {
					return String(e.value)
				}
			}
			return Null
		})
	}
	getAll := Native(func(args ...Value) Value {
		want := Arg(args, 0).GoString()
		out := NewArray()
		for _, e := range entries {
			if e.key == want {
				out = arrayAppend(out, String(e.value))
			}
		}
		return out
	})
	has := Native(func(args ...Value) Value {
		want := Arg(args, 0).GoString()
		for _, e := range entries {
			if e.key == want {
				return Bool(true)
			}
		}
		return Bool(false)
	})
	toString := Native(func(_ ...Value) Value {
		var parts []string
		for _, e := range entries {
			parts = append(parts, e.key+"="+e.value)
		}
		return String(strings.Join(parts, "&"))
	})
	Set(obj, String("get"), find())
	Set(obj, String("getAll"), getAll)
	Set(obj, String("has"), has)
	Set(obj, String("toString"), toString)
	Set(obj, String("size"), Number(float64(len(entries))))
	return obj
}
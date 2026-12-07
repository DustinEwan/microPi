package ts2goext

// Node builtin host coverage: node:url (T14 batch 1).
//
// fileURLToPath / pathToFileURL / URL parsing. The URL class in the shim is
// a thin wrapper over UrlParse; instance properties are snapshotted at
// construction (mutation of search/hash does not re-serialize href — a
// documented divergence for T13).

import (
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

// UrlFileURLToPath implements __ts2goHost_urlFileURLToPath.
// Non-file or malformed URLs raise a TypeError, matching Node.
func UrlFileURLToPath(raw tsgo.Value) tsgo.Value {
	u, err := url.Parse(txt(raw))
	if err != nil || u.Scheme != "file" {
		tsgo.Throw(tsgo.TypeError("The \"url\" argument must be a valid URL object or a file: URL string"))
	}
	if u.Host != "" && u.Host != "localhost" {
		tsgo.Throw(tsgo.TypeError("File URL host must be \"localhost\" or empty on " + runtime.GOOS))
	}
	p := u.Path
	if runtime.GOOS == "windows" {
		// file:///C:/foo parses with Path "/C:/foo"; Node maps that to C:\foo.
		if len(p) >= 3 && p[0] == '/' && isASCIILetter(p[1]) && p[2] == ':' {
			p = p[1:]
		}
		p = strings.ReplaceAll(p, "/", `\`)
	}
	return strv(p)
}

// UrlPathToFileURL implements __ts2goHost_urlPathToFileURL. Relative paths
// are resolved against the working directory, matching Node.
func UrlPathToFileURL(path tsgo.Value) tsgo.Value {
	p := txt(path)
	if !filepath.IsAbs(p) {
		if wd, err := os.Getwd(); err == nil {
			p = filepath.Join(wd, p)
		}
	}
	if runtime.GOOS == "windows" {
		p = strings.ReplaceAll(p, `\`, "/")
	}
	u := &url.URL{Scheme: "file", Path: p}
	return strv(u.String())
}

// urlComponents is the JSON shape returned by UrlParse.
type urlComponents struct {
	Href         string            `json:"href"`
	Origin       string            `json:"origin"`
	Protocol     string            `json:"protocol"`
	Username     string            `json:"username"`
	Password     string            `json:"password"`
	Host         string            `json:"host"`
	Hostname     string            `json:"hostname"`
	Port         string            `json:"port"`
	Pathname     string            `json:"pathname"`
	Search       string            `json:"search"`
	Hash         string            `json:"hash"`
	SearchParams map[string]string `json:"searchParams"`
}

// UrlParse implements __ts2goHost_urlParse(href, base). Returns a JSON
// object with the URL's components; invalid URLs raise a TypeError.
func UrlParse(href, base tsgo.Value) tsgo.Value {
	u, err := url.Parse(txt(href))
	if err != nil {
		tsgo.Throw(tsgo.TypeError("Invalid URL: " + txt(href)))
	}
	if b := txt(base); b != "" {
		baseURL, err := url.Parse(b)
		if err != nil {
			tsgo.Throw(tsgo.TypeError("Invalid base URL: " + b))
		}
		u = baseURL.ResolveReference(u)
	}
	// Node's WHATWG parser normalizes an empty path to "/" for special
	// schemes (http:, https:, ws:, wss:, ftp:, file:); mirror that so href
	// and pathname agree with Node.
	if u.Host != "" && u.Path == "" && isSpecialScheme(u.Scheme) {
		u.Path = "/"
	}
	comp := urlComponents{
		Href:     u.String(),
		Protocol: u.Scheme + ":",
		Username: u.User.Username(),
		Host:     u.Host,
		Pathname: u.EscapedPath(),
	}
	if pw, ok := u.User.Password(); ok {
		comp.Password = pw
	}
	if host, port, err := net.SplitHostPort(u.Host); err == nil {
		comp.Hostname = host
		comp.Port = port
	} else {
		comp.Hostname = u.Host
	}
	if u.RawQuery != "" {
		comp.Search = "?" + u.RawQuery
	}
	if u.Fragment != "" {
		comp.Hash = "#" + u.Fragment
	}
	// searchParams is a plain object of the last value per key; a real
	// URLSearchParams class is deferred (documented divergence).
	if values, err := url.ParseQuery(u.RawQuery); err == nil {
		comp.SearchParams = map[string]string{}
		for key, vals := range values {
			if len(vals) > 0 {
				comp.SearchParams[key] = vals[len(vals)-1]
			}
		}
	} else {
		comp.SearchParams = map[string]string{}
	}
	comp.Origin = urlOrigin(comp.Protocol, comp.Host)
	return strv(mustJSON(comp))
}

// urlOrigin mirrors Node's URL.origin: a real origin only for schemes that
// have one; everything else (including file:) is "null".
func urlOrigin(protocol, host string) string {
	switch protocol {
	case "http:", "https:", "ws:", "wss:", "ftp:":
		if host == "" {
			return "null"
		}
		return protocol + "//" + host
	}
	return "null"
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isSpecialScheme(scheme string) bool {
	switch scheme {
	case "http", "https", "ws", "wss", "ftp", "file":
		return true
	}
	return false
}

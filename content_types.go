package wsfn

import (
	"fmt"
	"mime"
	"net/http"
	"sort"
	"strings"
)

// normalizeExtension returns an extension as it is matched: lower case with a
// leading dot, so "XML", "xml" and ".xml" are one. It is not ok for an empty
// extension, a bare dot or one with a character that cannot be in a path
// segment's extension.
func normalizeExtension(ext string) (string, bool) {
	ext = strings.ToLower(ext)
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	if ext == "." || !printableASCII(ext) || strings.ContainsAny(ext, "/\\ ?#") {
		return "", false
	}
	return ext, true
}

// validateContentTypes checks the [content_types] table of a configuration can
// be applied: every extension is an extension (written once, in any case, with
// or without the dot), and every type is an ASCII media type of the form
// type/subtype, optionally with parameters (text/plain; charset=utf-8), because
// it is sent in a Content-Type header. A type that cannot be sent is a
// configuration error (exit 78).
//
// @param m {map[string]string} extension to media type
// @returns {error} nil, or an error of class ExitConfig naming the entry
// @example
//
//	err := validateContentTypes(map[string]string{".wasm": "application/wasm"})
func validateContentTypes(m map[string]string) error {
	bad := func(format string, a ...interface{}) error {
		return ConfigError(fmt.Errorf("content_types: "+format, a...))
	}
	seen := map[string]string{}
	for ext, ctype := range m {
		norm, ok := normalizeExtension(ext)
		if !ok {
			return bad("%q is not a file extension (use .xml)", ext)
		}
		if other, dup := seen[norm]; dup {
			return bad("%q and %q are the same extension", other, ext)
		}
		seen[norm] = ext
		if !printableASCII(ctype) {
			return bad("%q: the type %q must be printable ASCII, because it is sent in an HTTP header", ext, ctype)
		}
		mediaType, _, err := mime.ParseMediaType(ctype)
		if err != nil {
			return bad("%q: %q is not a media type: %s", ext, ctype, err)
		}
		parts := strings.Split(mediaType, "/")
		if len(parts) != 2 || !isToken(parts[0]) || !isToken(parts[1]) {
			return bad("%q: %q is not a type/subtype (for example application/xml)", ext, ctype)
		}
	}
	return nil
}

// ContentTypeRouter sets the Content-Type of a response from the extension of
// the request path, using the table of [content_types] in a configuration. The
// extension is matched without regard to case and the longest one wins, so
// ".tar.gz" beats ".gz". A path with no configured extension is left to the
// handler behind it. The table should have been checked with
// validateContentTypes; an empty table returns next.
//
// @param types {map[string]string} extension to media type
// @param next {http.Handler} the handler that serves the file
// @returns {http.Handler} a handler that sets the type first
// @example
//
//	mux.Handle("/", wsfn.ContentTypeRouter(map[string]string{".xml": "application/xml"}, http.FileServer(fs)))
func ContentTypeRouter(types map[string]string, next http.Handler) http.Handler {
	if len(types) == 0 {
		return next
	}
	byExt := map[string]string{}
	for ext, ctype := range types {
		if norm, ok := normalizeExtension(ext); ok {
			byExt[norm] = ctype
		}
	}
	exts := make([]string, 0, len(byExt))
	for ext := range byExt {
		exts = append(exts, ext)
	}
	// Longest first, so ".tar.gz" is looked for before ".gz".
	sort.Slice(exts, func(i, j int) bool { return len(exts[i]) > len(exts[j]) })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lower := strings.ToLower(r.URL.Path)
		for _, ext := range exts {
			if strings.HasSuffix(lower, ext) {
				w.Header().Set("Content-Type", byExt[ext])
				break
			}
		}
		next.ServeHTTP(w, r)
	})
}

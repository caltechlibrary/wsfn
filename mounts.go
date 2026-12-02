package wsfn

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// This file holds the application handlers that a program embedding wsfn can
// mount at a path prefix (wsfn/DR-0011).

// mountEntry is a Mount with its prefix, which ends in a slash.
type mountEntry struct {
	prefix string
	Mount
}

// mountTable returns the mounts longest prefix first, so the first one that
// covers a path is the one that answers it.
func mountTable(m map[string]Mount) []mountEntry {
	table := make([]mountEntry, 0, len(m))
	for prefix, mount := range m {
		if !strings.HasSuffix(prefix, "/") {
			prefix += "/"
		}
		table = append(table, mountEntry{prefix, mount})
	}
	sort.Slice(table, func(i, j int) bool { return len(table[i].prefix) > len(table[j].prefix) })
	return table
}

// coveringMount returns the mount that answers a path: the longest prefix that
// covers the cleaned path.
func coveringMount(table []mountEntry, p string) (mountEntry, bool) {
	cleaned := routePath(p)
	for _, entry := range table {
		if strings.HasPrefix(cleaned, entry.prefix) {
			return entry, true
		}
	}
	return mountEntry{}, false
}

// validateMounts checks the mounts a program set: a prefix starts with a slash,
// there is a handler, and a policy of its own is one Validate accepts. A bad
// mount is a configuration error, exit 78, that names the prefix.
func validateMounts(m map[string]Mount) error {
	for _, prefix := range sortedKeys(m) {
		if !strings.HasPrefix(prefix, "/") {
			return ConfigError(fmt.Errorf("mounts: prefix %q must start with a slash", prefix))
		}
		if m[prefix].Handler == nil {
			return ConfigError(fmt.Errorf("mounts %q: no handler", prefix))
		}
		if err := m[prefix].CORS.Validate(); err != nil {
			return ConfigError(fmt.Errorf("mounts %q: %w", prefix, err))
		}
	}
	return nil
}

// MountRouter sends a request to the mount that covers its path, the longest
// prefix winning, with the request as the client sent it (the prefix is not
// removed). It wins over a reverse proxy route and a file of the same path. A
// path no mount covers goes to next. With no mounts it returns next.
func MountRouter(m map[string]Mount, next http.Handler) http.Handler {
	if len(m) == 0 {
		return next
	}
	table := mountTable(m)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if entry, ok := coveringMount(table, r.URL.Path); ok {
			entry.Handler.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

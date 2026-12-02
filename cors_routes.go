package wsfn

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// This file holds CORS per path prefix, the cors_routes table (wsfn/DR-0011).

// isOffOnly reports whether a policy sets nothing but Off.
func (c *CORSPolicy) isOffOnly() bool {
	return c.Origin == "" && len(c.Origins) == 0 && len(c.Methods) == 0 && len(c.Options) == 0 &&
		len(c.Headers) == 0 && len(c.ExposedHeaders) == 0 && !c.AllowCredentials && c.MaxAge == 0
}

// validateCORSRoutes checks the cors_routes table: a prefix starts with a slash,
// an entry is a policy that Validate accepts (it has an origin) or is Off alone.
// A bad entry is a configuration error, exit 78, that names the prefix.
func validateCORSRoutes(m map[string]*CORSPolicy) error {
	for _, prefix := range sortedKeys(m) {
		if !strings.HasPrefix(prefix, "/") {
			return ConfigError(fmt.Errorf("cors_routes: prefix %q must start with a slash", prefix))
		}
		p := m[prefix]
		if p == nil {
			return ConfigError(fmt.Errorf("cors_routes %q: no policy: set origins, or off = true for no CORS", prefix))
		}
		if p.Off {
			if !p.isOffOnly() {
				return ConfigError(fmt.Errorf("cors_routes %q: off = true takes no other setting", prefix))
			}
			continue
		}
		if err := p.Validate(); err != nil {
			return ConfigError(fmt.Errorf("cors_routes %q: %w", prefix, err))
		}
	}
	return nil
}

// CORSRouter applies a CORS policy chosen by path (wsfn/DR-0011). For a path a
// mount covers: the mount's own policy, else the cors_routes entry with the
// longest prefix covering it, else none, whatever service says, because a
// program's own handlers fail closed. For any other path: the cors_routes
// entry with the longest prefix, else service. An entry that is Off sends no
// CORS headers and answers no preflight with an allow. With no entries and no
// mounts it is service.Handler.
func CORSRouter(service *CORSPolicy, routes map[string]*CORSPolicy, mounts map[string]Mount, next http.Handler) http.Handler {
	serviceHandler := service.Handler(next)
	if len(routes) == 0 && len(mounts) == 0 {
		return serviceHandler
	}
	type route struct {
		prefix  string
		handler http.Handler
	}
	var table []route
	for prefix, policy := range routes {
		if !strings.HasSuffix(prefix, "/") {
			prefix += "/"
		}
		handler := next
		if policy != nil && !policy.Off {
			handler = policy.Handler(next)
		}
		table = append(table, route{prefix, handler})
	}
	sort.Slice(table, func(i, j int) bool { return len(table[i].prefix) > len(table[j].prefix) })
	// The handler of each mount that has a policy of its own.
	mountTab := mountTable(mounts)
	ownPolicy := map[string]http.Handler{}
	for _, entry := range mountTab {
		if entry.CORS != nil {
			ownPolicy[entry.prefix] = entry.CORS.Handler(next)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleaned := routePath(r.URL.Path)
		mount, mounted := coveringMount(mountTab, r.URL.Path)
		if mounted {
			if handler, ok := ownPolicy[mount.prefix]; ok {
				handler.ServeHTTP(w, r)
				return
			}
		}
		for _, rt := range table {
			if strings.HasPrefix(cleaned, rt.prefix) {
				rt.handler.ServeHTTP(w, r)
				return
			}
		}
		if mounted {
			// A mount with no policy of its own and no entry covering it:
			// no CORS headers, and the preflight is the handler's to answer.
			next.ServeHTTP(w, r)
			return
		}
		serviceHandler.ServeHTTP(w, r)
	})
}

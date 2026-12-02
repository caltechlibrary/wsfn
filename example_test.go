package wsfn_test

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/caltechlibrary/wsfn"
)

// ExampleWebService_Run_embedding is the example in docs/embedding.md: a program
// that serves its own API through wsfn and no files. It is compiled by go test
// and not run (it has no Output comment), so the documented API stays real.
func ExampleWebService_Run_embedding() {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "hello from %s\n", r.URL.Path)
	})
	ws := &wsfn.WebService{
		// Serve no files. With an empty htdocs wsfn would serve the working
		// directory.
		NoStatic: true,
		Http:     &wsfn.Service{Scheme: "http", Host: "localhost", Port: "8001"},
		Mounts: map[string]wsfn.Mount{
			// No CORS headers unless the mount has a policy (or cors_routes
			// covers it).
			"/api/": {Handler: api},
			"/public/": {
				Handler: api,
				CORS:    &wsfn.CORSPolicy{Origins: []string{"https://app.example.org"}},
			},
		},
	}
	if err := ws.Run(); err != nil {
		log.Print(err)
		os.Exit(wsfn.ExitCode(err))
	}
}

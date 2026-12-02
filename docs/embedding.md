
# wsfn

- Example [webserver.toml](webservice.toml-example) an example configuration file with comments.

Generate a default "webserver.toml" with the following command.

```bash
    webserver init webserver.toml
```

You can then edit the TOML file with your favorite text editor.

## Embedding in a Go program

A program can use the server for its own handlers and keep the rest of wsfn:
logging, the dot-file and CORS rules, access control, redirects, a reverse proxy
and response headers. Set the same fields the configuration file has, and add
`Mounts`, which only Go can set.

```go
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
```

`ExampleWebService_Run_embedding` in `example_test.go` is this program; go test
compiles it.

A mount is an `http.Handler` for a path prefix:

- it gets the request as the client sent it, the prefix included;
- the longest prefix wins, and it wins over a reverse proxy route and a file of
  the same path;
- it sits behind access control, so `Access` (with `Routes` or `RouteUsers`)
  protects it like any other path, and a request that is refused never reaches it;
- it sends no CORS headers unless its own `CORS` policy, or a `CORSRoutes` entry
  that covers its prefix, says so. The service's `CORS` policy applies to what
  wsfn serves itself and not to a mount, so an API is closed to other origins
  until the program opens it;
- `ResponseHeaders` and `RemoteUserHeader` apply to it as to everything else.

Set `NoStatic` when the program serves no files. A bad mount (a prefix that does
not start with a slash, no handler, a policy with no origin) is a configuration
error, exit 78, when `Run` starts.

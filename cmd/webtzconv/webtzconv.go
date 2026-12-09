// webtzconv.go - a time zone conversion web service built with wsfn: the
// command line, and the wsfn.WebService that runs the handler (handler.go).
// It is the worked example of a service built on wsfn, and a service that
// webserver can proxy to (docs/webtzconv.md).
//
// Copyright (c) 2026, Caltech
// All rights not granted herein are expressly reserved by Caltech
//
// Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:
//
// 1. Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.
//
// 2. Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.
//
// 3. Neither the name of the copyright holder nor the names of its contributors may be used to endorse or promote products derived from this software without specific prior written permission.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path"
	"strconv"
	"syscall"
	"time"

	// Carry the time zone database, so the service needs no files.
	_ "time/tzdata"

	"github.com/caltechlibrary/wsfn"
)

// Where the service listens when no URL is given. It is not webserver's
// default port (8000), so the two can run side by side.
const (
	defaultHost = "localhost"
	defaultPort = "8001"
)

// now is the clock; tests replace it.
var now = time.Now

// listenAddress reads the words left on the command line after the options:
// none (the default address) or one URL, such as http://localhost:9090. It is
// http only, has no path, query or login, and a host without a port means port
// 80, as it does for webserver's start.
//
// @param args {[]string} the words after the options
// @returns {string} the host (an IPv6 address without brackets)
// @returns {string} the port
// @returns {error} a usage error (exit 2) for anything else
func listenAddress(args []string) (host, port string, err error) {
	switch len(args) {
	case 0:
		return defaultHost, defaultPort, nil
	case 1:
	default:
		return "", "", wsfn.UsageError(fmt.Errorf("expecting at most one URL, got %d words", len(args)))
	}
	word := args[0]
	u, err := url.Parse(word)
	if err != nil || u.Scheme == "" || u.Host == "" && u.Opaque == "" {
		return "", "", wsfn.UsageError(fmt.Errorf("%q is not a URL such as http://localhost:8001 (nor help, version or license)", word))
	}
	switch {
	case u.Scheme == "https":
		return "", "", wsfn.UsageError(fmt.Errorf("https is not supported: run webtzconv on http and put it behind webserver, which serves https (%q)", word))
	case u.Scheme != "http":
		return "", "", wsfn.UsageError(fmt.Errorf("the scheme %q is not supported, only http (%q)", u.Scheme, word))
	case u.Hostname() == "":
		return "", "", wsfn.UsageError(fmt.Errorf("%q has no host name", word))
	case (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil:
		return "", "", wsfn.UsageError(fmt.Errorf("%q must be only a scheme, host and port: webtzconv serves from the root", word))
	}
	port = u.Port()
	if port == "" {
		port = "80"
	}
	if n, err := strconv.Atoi(port); err != nil || n < 0 || n > 65535 {
		return "", "", wsfn.UsageError(fmt.Errorf("the port %q must be a number from 0 to 65535", port))
	}
	return u.Hostname(), port, nil
}

// newService is the wsfn service that runs the handler: no static files, one
// mount at "/" holding the handler, listening on host:port. A program built
// on wsfn gets its logging, error pages, response headers, shutdown and the
// rest of the server this way (docs/embedding.md).
func newService(host, port string) (*wsfn.WebService, error) {
	return &wsfn.WebService{
		NoStatic: true,
		Http:     &wsfn.Service{Scheme: "http", Host: host, Port: port},
		Mounts: map[string]wsfn.Mount{
			"/": {Handler: newHandler(net.JoinHostPort(host, port))},
		},
	}, nil
}

// printHelp answers the help options and the help verb, as webserver's does:
// no words print the manual, "topics" lists the help topics, a topic's name
// prints that topic, and an unknown topic is a usage error (exit 2).
func printHelp(w, stderr io.Writer, words []string, appName, version, releaseDate, releaseHash string) int {
	manual := wsfn.FmtHelp(wsfn.WebtzconvMainHelp, appName, version, releaseDate, releaseHash)
	if len(words) > 0 {
		return wsfn.RunHelp(appName, manual, wsfn.WebtzconvHelpSections, words, w, stderr)
	}
	fmt.Fprintf(w, "%s\n", manual)
	return int(wsfn.ExitOK)
}

// fail writes err to stderr and returns its exit code (workspace DR-0014).
func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "%s\n", err)
	return wsfn.ExitCode(err)
}

// run is webtzconv without the process around it: it takes the command line
// (args[0] is the program name) and the three standard streams, and returns
// the exit code, so every path can be tested.
//
// @param args {[]string} the program name followed by its arguments
// @param stdin {io.Reader} standard input (not used)
// @param stdout {io.Writer} standard output
// @param stderr {io.Writer} standard error
// @returns {int} the exit code, one of the codes the manual lists under EXIT STATUS
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	appName := path.Base(args[0])
	version, releaseDate, releaseHash := wsfn.Version, wsfn.ReleaseDate, wsfn.ReleaseHash

	var showHelp, showLicense, showVersion bool
	flagSet := flag.NewFlagSet(appName, flag.ContinueOnError)
	flagSet.SetOutput(stderr)
	flagSet.BoolVar(&showHelp, "help", false, "display help")
	flagSet.BoolVar(&showLicense, "license", false, "display license")
	flagSet.BoolVar(&showVersion, "version", false, "display version")
	if err := flagSet.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return printHelp(stdout, stderr, nil, appName, version, releaseDate, releaseHash)
		}
		return int(wsfn.ExitUsage)
	}
	words := flagSet.Args()

	// -help alone prints the manual; -help topics lists the help topics and
	// -help TOPIC prints one.
	if showHelp {
		return printHelp(stdout, stderr, words, appName, version, releaseDate, releaseHash)
	}
	if showLicense {
		fmt.Fprint(stdout, wsfn.LicenseText)
		return int(wsfn.ExitOK)
	}
	if showVersion {
		fmt.Fprintf(stdout, "%s %s %s\n", appName, version, releaseHash)
		return int(wsfn.ExitOK)
	}
	// help, version and license are reserved words: they do what the options do.
	if len(words) > 0 {
		switch words[0] {
		case "help":
			return printHelp(stdout, stderr, words[1:], appName, version, releaseDate, releaseHash)
		case "version", "license":
			if len(words) > 1 {
				return fail(stderr, wsfn.UsageError(fmt.Errorf("%s takes no words, got %q", words[0], words[1])))
			}
			if words[0] == "license" {
				fmt.Fprint(stdout, wsfn.LicenseText)
			} else {
				fmt.Fprintf(stdout, "%s %s %s\n", appName, version, releaseHash)
			}
			return int(wsfn.ExitOK)
		}
	}

	host, port, err := listenAddress(words)
	if err != nil {
		return fail(stderr, err)
	}
	ws, err := newService(host, port)
	if err != nil {
		return fail(stderr, err)
	}
	// Stop cleanly on SIGINT and SIGTERM: stop listening, let the requests
	// being answered finish.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigs)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-sigs:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			ws.Shutdown(ctx)
		case <-done:
		}
	}()
	if err := ws.Run(); err != nil {
		return fail(stderr, err)
	}
	return int(wsfn.ExitOK)
}

func main() {
	os.Exit(run(os.Args, os.Stdin, os.Stdout, os.Stderr))
}

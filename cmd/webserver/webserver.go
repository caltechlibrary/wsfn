//
// webserver.go - A simple web server for site development.
// Focus is on demonstrating the functionality provided by wsfn.go
// package.
//
// @author R. S. Doiel, <rsdoiel@caltech.edu>
//
// Copyright (c) 2023, Caltech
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
//
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/ioutil"
	"net/url"
	"os"
	"path"
	"strings"

	// Caltech Library packages
	"github.com/caltechlibrary/wsfn"

	// 3rd Party packages
	"github.com/BurntSushi/toml"
)

// initWebService creates an initialization file.
func initWebService(args []string) error {
	var (
		err error
	)
	// webserver.toml is the file start loads from the current directory.
	fName := "webserver.toml"
	switch {
	case len(args) > 1:
		return wsfn.UsageError(fmt.Errorf("Init expects a single filename ending in .toml or .json"))
	case len(args) == 1:
		fName = args[0]
	}
	if _, err = os.Stat(fName); os.IsNotExist(err) == false {
		return wsfn.CantCreateError(fmt.Errorf("%q already exists", fName))
	}
	src := wsfn.DefaultInit()
	if strings.HasSuffix(fName, ".json") {
		o := new(wsfn.WebService)
		if _, err = toml.Decode(string(src), &o); err != nil {
			return err
		}
		src, err = json.MarshalIndent(o, "", "    ")
		if err != nil {
			return err
		}
	}
	if err = ioutil.WriteFile(fName, src, 0660); err != nil {
		if os.IsPermission(err) {
			return wsfn.NoPermissionError(err)
		}
		return wsfn.CantCreateError(err)
	}
	return nil
}

// setDocRootWebService sets the document root in an initialization file.
func setDocRootWebService(args []string) error {
	fName, docRoot := "", ""
	switch {
	case len(args) == 2:
		fName, docRoot = args[0], args[1]
	default:
		return wsfn.UsageError(fmt.Errorf("expecting web service filename and a single document root"))
	}
	ws, err := wsfn.LoadWebService(fName)
	if err != nil {
		return err
	}
	ws.DocRoot = docRoot
	return ws.DumpWebService(fName)
}

// setAccessFile sets the access file
func setAccessFile(args []string) error {
	fName, accessFile := "", ""
	switch {
	case len(args) == 2:
		fName, accessFile = args[0], args[1]
	default:
		return wsfn.UsageError(fmt.Errorf("expecting web service filename and a single access filename"))
	}
	if _, err := os.Stat(accessFile); os.IsNotExist(err) {
		return fmt.Errorf("%q, %w", accessFile, err)
	}
	ws, err := wsfn.LoadWebService(fName)
	if err != nil {
		return err
	}
	ws.AccessFile = accessFile
	return ws.DumpWebService(fName)
}

// setURL sets the scheme, hostname and port to listen on.
// If the scheme is https it sets the https configuration, if http
// sets the http configuration
func setURL(args []string) error {
	var (
		service *wsfn.Service
		fName   string
		uri     string
	)
	switch {
	case len(args) == 2:
		fName, uri = args[0], args[1]
	default:
		return wsfn.UsageError(fmt.Errorf("expecting web service filename and a single URL"))
	}
	u, err := url.Parse(uri)
	if err != nil {
		return wsfn.UsageError(err)
	}
	ws, err := wsfn.LoadWebService(fName)
	if err != nil {
		return err
	}
	switch u.Scheme {
	case "https":
		if ws.Https == nil {
			ws.Https = new(wsfn.Service)
		}
		service = ws.Https
	case "http":
		if ws.Http == nil {
			ws.Http = new(wsfn.Service)
		}
		service = ws.Http
	default:
		return wsfn.UsageError(fmt.Errorf("%s is an unsupported scheme", u.Scheme))
	}
	service.Scheme = u.Scheme
	if strings.Contains(u.Host, ":") {
		p := strings.SplitN(u.Host, ":", 2)
		service.Host, service.Port = p[0], p[1]
	} else {
		service.Host = u.Host
	}
	switch u.Scheme {
	case "https":
		if service.Port == "" {
			service.Port = "443"
		}
		ws.Https = service
	case "http":
		if service.Port == "" {
			service.Port = "80"
		}
		ws.Http = service
	}
	return ws.DumpWebService(fName)
}

// Sets the cert.pem file to used for TLS
func setCertPEM(args []string) error {
	fName, certPEM := "", ""
	switch {
	case len(args) == 2:
		fName, certPEM = args[0], args[1]
	default:
		return wsfn.UsageError(fmt.Errorf("expecting web service filename and a path to cert.pem"))
	}
	if _, err := os.Stat(certPEM); os.IsNotExist(err) {
		return fmt.Errorf("%q does not exist: %w", certPEM, err)
	}
	ws, err := wsfn.LoadWebService(fName)
	if err != nil {
		return err
	}
	if ws.Https == nil {
		ws.Https = new(wsfn.Service)
	}
	ws.Https.CertPEM = certPEM
	return ws.DumpWebService(fName)
}

// Sets the key.pem file to used for TLS
func setKeyPEM(args []string) error {
	fName, keyPEM := "", ""
	switch {
	case len(args) == 2:
		fName, keyPEM = args[0], args[1]
	default:
		return wsfn.UsageError(fmt.Errorf("expecting web service filename and a path to key.pem"))
	}
	if _, err := os.Stat(keyPEM); os.IsNotExist(err) {
		return fmt.Errorf("%q does not exist: %w", keyPEM, err)
	}
	ws, err := wsfn.LoadWebService(fName)
	if err != nil {
		return err
	}
	if ws.Https == nil {
		ws.Https = new(wsfn.Service)
	}
	ws.Https.KeyPEM = keyPEM
	return ws.DumpWebService(fName)
}

func startService(args []string) error {
	var (
		cfg string
		ws  *wsfn.WebService
		err error
	)
	// check for local config
	if _, err := os.Stat("webserver.toml"); os.IsNotExist(err) == false {
		cfg = "webserver.toml"
	} else if _, err := os.Stat("webserver.json"); os.IsNotExist(err) == false {
		cfg = "webserver.json"
	}
	// Load a default configuration
	if cfg != "" {
		ws, err = wsfn.LoadWebService(cfg)
		if err != nil {
			return fmt.Errorf("%q, %w", cfg, err)
		}
	} else {
		ws = wsfn.DefaultWebService()
	}
	// Adhoc overrides
	for _, arg := range args {
		switch {
		case strings.HasSuffix(arg, ".toml") || strings.HasSuffix(arg, ".json"):
			ws, err = wsfn.LoadWebService(arg)
			if err != nil {
				return fmt.Errorf("%q failed, %w", arg, err)
			}
		case strings.Contains(arg, "://"):
			if err = applyOverride(ws, arg); err != nil {
				return err
			}
		default:
			ws.DocRoot = arg
		}
	}
	// Now we should be ready to run the web server
	return ws.Run()
}

// applyOverride applies a URL given on the command line to the http or https
// service it names, creating the service if the configuration did not define
// it.
//
// @param ws {*wsfn.WebService} the service to change
// @param arg {string} a URL such as http://localhost:8080
// @returns {error} a usage error (exit 2) if the URL does not parse or its scheme is not http or https
// @example
//
//	err := applyOverride(ws, "http://localhost:8080")
func applyOverride(ws *wsfn.WebService, arg string) error {
	u, err := url.Parse(arg)
	if err != nil {
		return wsfn.UsageError(fmt.Errorf("url parse %s, %w", arg, err))
	}
	host, port := u.Hostname(), u.Port()
	// A URL with no port means the port of its scheme.
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	switch u.Scheme {
	case "http":
		if ws.Http == nil {
			ws.Http = new(wsfn.Service)
		}
		ws.Http.Scheme = u.Scheme
		ws.Http.Host = host
		ws.Http.Port = port
	case "https":
		if ws.Https == nil {
			ws.Https = new(wsfn.Service)
		}
		ws.Https.Scheme = u.Scheme
		ws.Https.Host = host
		ws.Https.Port = port
	default:
		return wsfn.UsageError(fmt.Errorf("Unsupported scheme %q", u.String()))
	}
	return nil
}

// showHelpTopic displays help for a specific topic or the main help. It
// writes nothing and returns false for a topic it does not know.
func showHelpTopic(w io.Writer, topic, appName, version, releaseDate, releaseHash string) bool {
	var helpText string

	switch topic {
	case "", "help":
		helpText = wsfn.WebserverMainHelp
	case "config-file", "configuration":
		helpText = wsfn.WebserverConfigFileTopicHelp
	case "reverse-proxy":
		helpText = wsfn.WebserverReverseProxyTopicHelp
	case "static-website":
		helpText = wsfn.WebserverStaticWebsiteTopicHelp
	case "static-with-api":
		helpText = wsfn.WebserverStaticWithApiTopicHelp
	case "tls":
		helpText = wsfn.WebserverTlsTopicHelp
	case "auth", "authentication":
		helpText = wsfn.WebserverAuthTopicHelp
	case "cors":
		helpText = wsfn.WebserverCorsTopicHelp
	case "redirects":
		helpText = wsfn.WebserverRedirectsTopicHelp
	case "markdown-web", "markdown":
		helpText = wsfn.WebserverMarkdownWebTopicHelp
	default:
		return false
	}

	fmt.Fprintf(w, "%s\n", wsfn.FmtHelp(helpText, appName, version, releaseDate, releaseHash))
	return true
}

// unknownHelpTopic writes the unknown-topic message, followed by the main
// help, to w.
func unknownHelpTopic(w io.Writer, topic, appName, version, releaseDate, releaseHash string) {
	fmt.Fprintf(w, "Unknown help topic: %s\n\n", topic)
	fmt.Fprintf(w, "%s\n", wsfn.FmtHelp(wsfn.WebserverMainHelp, appName, version, releaseDate, releaseHash))
}


// fail writes err to stderr and returns its exit code (workspace DR-0014).
func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "%s\n", err)
	return wsfn.ExitCode(err)
}

// run is webserver without the process around it: it takes the command line
// (args[0] is the program name) and the three standard streams, and returns
// the exit code, so every failure path can be tested.
//
// @param args {[]string} the program name followed by its arguments
// @param stdin {io.Reader} standard input (not used)
// @param stdout {io.Writer} standard output
// @param stderr {io.Writer} standard error
// @returns {int} the exit code, one of the DR-0014 codes the manual lists under EXIT STATUS
// @example
//
//	os.Exit(run(os.Args, os.Stdin, os.Stdout, os.Stderr))
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	appName := path.Base(args[0])
	// NOTE: The following are set when version.go is generated
	version := wsfn.Version
	releaseDate := wsfn.ReleaseDate
	releaseHash := wsfn.ReleaseHash
	rest := args[1:]

	// Handle -help TOPIC before flag parsing, which only knows -help.
	helpTopic := ""
	for i := 0; i < len(rest)-1; i++ {
		if rest[i] == "-help" && len(rest[i+1]) > 0 && rest[i+1][0] != '-' {
			helpTopic = rest[i+1]
			if !showHelpTopic(stdout, helpTopic, appName, version, releaseDate, releaseHash) {
				unknownHelpTopic(stderr, helpTopic, appName, version, releaseDate, releaseHash)
				return int(wsfn.ExitUsage)
			}
			return int(wsfn.ExitOK)
		}
	}

	// Standard Options
	var (
		showHelp, showLicense, showVersion, quiet bool
		outputFName                               string
	)
	flagSet := flag.NewFlagSet(appName, flag.ContinueOnError)
	flagSet.SetOutput(stderr)
	flagSet.BoolVar(&showHelp, "help", false, "display help")
	flagSet.BoolVar(&showLicense, "license", false, "display license")
	flagSet.BoolVar(&showVersion, "version", false, "display version")
	flagSet.BoolVar(&quiet, "quiet", false, "suppress error messages")
	flagSet.StringVar(&outputFName, "o", "", "write output to filename")
	if err := flagSet.Parse(rest); err != nil {
		if err == flag.ErrHelp {
			showHelpTopic(stdout, "", appName, version, releaseDate, releaseHash)
			return int(wsfn.ExitOK)
		}
		return int(wsfn.ExitUsage)
	}
	args = flagSet.Args()

	// Process flags and update the environment as needed.
	if showHelp {
		showHelpTopic(stdout, "", appName, version, releaseDate, releaseHash)
		return int(wsfn.ExitOK)
	}
	if showLicense {
		fmt.Fprint(stdout, wsfn.LicenseText)
		return int(wsfn.ExitOK)
	}
	if showVersion {
		fmt.Fprintf(stdout, "%s %s %s\n", appName, version, releaseHash)
		return int(wsfn.ExitOK)
	}

	out := stdout
	if outputFName != "" && outputFName != "-" {
		f, err := os.Create(outputFName)
		if err != nil {
			if os.IsPermission(err) {
				return fail(stderr, wsfn.NoPermissionError(err))
			}
			return fail(stderr, wsfn.CantCreateError(err))
		}
		defer f.Close()
		out = f
	}

	if len(args) == 0 {
		return fail(stderr, wsfn.UsageError(fmt.Errorf("Missing an action (e.g. start, init)")))
	}
	verb, args := args[0], args[1:]
	var err error
	switch verb {
	case "help":
		topic := ""
		if len(args) > 0 {
			topic = args[0]
		}
		if !showHelpTopic(out, topic, appName, version, releaseDate, releaseHash) {
			unknownHelpTopic(stderr, topic, appName, version, releaseDate, releaseHash)
			return int(wsfn.ExitUsage)
		}
	case "init":
		err = initWebService(args)
	case "htdocs":
		err = setDocRootWebService(args)
	case "url":
		err = setURL(args)
	case "cert_pem":
		err = setCertPEM(args)
	case "key_pem":
		err = setKeyPEM(args)
	case "access":
		err = setAccessFile(args)
	case "start":
		err = startService(args)
	default:
		err = wsfn.UsageError(fmt.Errorf("Unknown action %q", verb))
	}
	if err != nil {
		return fail(stderr, err)
	}
	return int(wsfn.ExitOK)
}

func main() {
	os.Exit(run(os.Args, os.Stdin, os.Stdout, os.Stderr))
}

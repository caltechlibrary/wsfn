//
// webaccess.go - Generates/Manages a "access.toml" file.
// for use with wsfn basic auth services. "access.toml" is
// analogous to Apache's htpasswd file but uses a different
// format including identifying the authentication setup of the
// web service instanciated with wsfn.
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
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"

	// X packages
	"golang.org/x/crypto/ssh/terminal"

	// Caltech Library packages
	"github.com/caltechlibrary/wsfn"
)

// readPassword reads a password from the terminal without echoing it. It is a
// variable so tests can answer without a terminal.
var readPassword = func() ([]byte, error) {
	return terminal.ReadPassword(0)
}

func initAccess(fName string) error {
	if fName == "" {
		fName = "access.toml"
	}
	if _, err := os.Stat(fName); os.IsNotExist(err) == false {
		return wsfn.CantCreateError(fmt.Errorf("%q already exists", fName))
	}
	a := new(wsfn.Access)
	a.AuthType = "basic"
	a.Encryption = "argon2id"
	return a.DumpAccess(fName)
}

func updateAccess(fName, username, password string) error {
	a, err := wsfn.LoadAccess(fName)
	if err != nil {
		return err
	}
	if a.UpdateAccess(username, password) == false {
		return wsfn.ConfigError(fmt.Errorf("Failed to update %s, unsupported encryption %q in %s", username, a.Encryption, fName))
	}
	return a.DumpAccess(fName)
}

func removeAccess(fName, username string) error {
	a, err := wsfn.LoadAccess(fName)
	if err != nil {
		return err
	}
	if a.RemoveAccess(username) == false {
		return wsfn.NegativeError(fmt.Errorf("Failed to find %s", username))
	}
	return a.DumpAccess(fName)
}

func listAccess(w io.Writer, fName string) error {
	var (
		a   *wsfn.Access
		err error
	)
	a, err = wsfn.LoadAccess(fName)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(a.Map))
	for key := range a.Map {
		if key != "" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Fprintf(w, "%s\n", key)
	}
	return nil
}

// testAccess checks a login. It returns true as its first value when the login
// works but the user's hash was made with older settings than a new password
// gets, so the password should be set again.
func testAccess(fName, username, password string) (bool, error) {
	var (
		a   *wsfn.Access
		err error
	)
	// See if fName exists
	if _, err = os.Stat(fName); os.IsNotExist(err) {
		return false, err
	}
	a, err = wsfn.LoadAccess(fName)
	if err != nil {
		return false, err
	}
	if a.Login(username, password) == false {
		return false, wsfn.NegativeError(fmt.Errorf("Failed to authenticate %s", username))
	}
	return a.NeedsRehash(username), nil
}

func listRoutes(w io.Writer, a *wsfn.Access) error {
	for _, route := range a.Routes {
		fmt.Fprintf(w, "%s\n", route)
	}
	return nil
}

func updateRoutes(fName string, a *wsfn.Access, args []string) error {
	for _, arg := range args {
		if strings.HasPrefix(arg, "/") == false {
			arg = "/" + arg
		}
		if strings.HasSuffix(arg, "/") == false {
			arg += "/"
		}
		for _, route := range a.Routes {
			if strings.HasPrefix(arg, route) || strings.HasPrefix(route, arg) {
				return wsfn.NegativeError(fmt.Errorf("%q collides with %q", arg, route))
			}
		}
		a.Routes = append(a.Routes, arg)
		sort.Strings(a.Routes)
	}
	return a.DumpAccess(fName)
}

func removeRoutes(fName string, a *wsfn.Access, args []string) error {
	for _, arg := range args {
		routeFound := false
		if strings.HasPrefix(arg, "/") == false {
			arg = "/" + arg
		}
		for i, route := range a.Routes {
			if strings.Compare(arg, route) == 0 {
				a.Routes = append(a.Routes[:i], a.Routes[i+1:]...)
				routeFound = true
			}
		}
		if routeFound == false {
			return wsfn.NegativeError(fmt.Errorf("Could not find route %q", arg))
		}
	}
	sort.Strings(a.Routes)
	return a.DumpAccess(fName)
}

func manageRoutes(w io.Writer, args []string) error {
	var (
		verb  string
		fName string
	)
	switch len(args) {
	case 0:
		return wsfn.UsageError(fmt.Errorf("update, list, or remove?"))
	case 1:
		return wsfn.UsageError(fmt.Errorf("missing access filename"))
	case 2:
		verb, fName = args[0], args[1]
		args = []string{}
	default:
		verb, fName, args = args[0], args[1], args[2:]
	}
	a, err := wsfn.LoadAccess(fName)
	if err != nil {
		return err
	}
	switch verb {
	case "list":
		return listRoutes(w, a)
	case "update":
		return updateRoutes(fName, a, args)
	case "remove":
		return removeRoutes(fName, a, args)
	default:
		return wsfn.UsageError(fmt.Errorf("Unknown route action, %q", verb))
	}
}

// showHelpTopic displays help for a specific topic or the main help. It
// writes nothing and returns false for a topic it does not know.
func showHelpTopic(w io.Writer, topic, appName, version, releaseDate, releaseHash string) bool {
	var helpText string

	switch topic {
	case "", "help":
		helpText = wsfn.WebaccessMainHelp
	case "access-control", "access":
		helpText = wsfn.WebaccessAccessControlTopicHelp
	case "users":
		helpText = wsfn.WebaccessUsersTopicHelp
	case "encryption":
		helpText = wsfn.WebaccessEncryptionTopicHelp
	case "config", "configuration":
		helpText = wsfn.WebaccessConfigTopicHelp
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
	fmt.Fprintf(w, "%s\n", wsfn.FmtHelp(wsfn.WebaccessMainHelp, appName, version, releaseDate, releaseHash))
}

// fail writes err to stderr and returns its exit code (workspace DR-0014).
func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "%s\n", err)
	return wsfn.ExitCode(err)
}

// run is webaccess without the process around it: it takes the command line
// (args[0] is the program name) and the three standard streams, and returns
// the exit code, so every failure path can be tested.
//
// @param args {[]string} the program name followed by its arguments
// @param stdin {io.Reader} standard input (not used; passwords are read from the terminal)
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
	for i := 0; i < len(rest)-1; i++ {
		if rest[i] == "-help" && len(rest[i+1]) > 0 && rest[i+1][0] != '-' {
			topic := rest[i+1]
			if !showHelpTopic(stdout, topic, appName, version, releaseDate, releaseHash) {
				unknownHelpTopic(stderr, topic, appName, version, releaseDate, releaseHash)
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

	verb, fName, userid := "", "", ""
	switch len(args) {
	case 3:
		verb, fName, userid = args[0], args[1], args[2]
	case 2:
		verb, fName, userid = args[0], args[1], ""
	case 1:
		verb, fName, userid = args[0], "", ""
		if strings.Compare(verb, "routes") == 0 {
			return fail(stderr, wsfn.UsageError(fmt.Errorf("Missing action and parameters\ntry %s -h", appName)))
		}
	case 0:
		fmt.Fprintf(stderr, "%s\n", wsfn.FmtHelp(wsfn.WebaccessMainHelp, appName, version, releaseDate, releaseHash))
		return int(wsfn.ExitUsage)
	default:
		verb, fName, userid = args[0], "", ""
		if strings.Compare(verb, "routes") != 0 {
			return fail(stderr, wsfn.UsageError(fmt.Errorf("To many parameters, try %s -help", appName)))
		}
	}

	var err error
	switch verb {
	case "help":
		topic := ""
		if len(args) > 1 {
			topic = args[1]
		}
		if !showHelpTopic(out, topic, appName, version, releaseDate, releaseHash) {
			unknownHelpTopic(stderr, topic, appName, version, releaseDate, releaseHash)
			return int(wsfn.ExitUsage)
		}
	case "init":
		err = initAccess(fName)
	case "update", "remove", "test":
		// Check the command line before asking for a password.
		if userid == "" {
			return fail(stderr, wsfn.UsageError(fmt.Errorf("%s expects an access filename and a username", verb)))
		}
		switch verb {
		case "update":
			if err = updateWithPassword(stdout, fName, userid); err != nil {
				err = fmt.Errorf("update failed, %w", err)
			}
		case "remove":
			if err = removeAccess(fName, userid); err != nil {
				err = fmt.Errorf("remove failed, %w", err)
			}
		case "test":
			if err = testWithPassword(stdout, stderr, fName, userid); err != nil {
				err = fmt.Errorf("test failed, %w", err)
			}
		}
	case "list":
		if err = listAccess(out, fName); err != nil {
			err = fmt.Errorf("list failed, %w", err)
		}
	case "routes":
		if err = manageRoutes(out, args[1:]); err != nil {
			err = fmt.Errorf("%s %s, failed\n%w", appName, strings.Join(args, " "), err)
		}
	default:
		err = wsfn.UsageError(fmt.Errorf("Unknown action %q, try %s -help", verb, appName))
	}
	if err != nil {
		return fail(stderr, err)
	}
	return int(wsfn.ExitOK)
}

// updateWithPassword asks for a password on the terminal and sets it for
// username in the access file fName.
func updateWithPassword(stdout io.Writer, fName, username string) error {
	fmt.Fprintf(stdout, "Enter a password:\n")
	password, err := readPassword()
	if err != nil {
		return wsfn.IOError(err)
	}
	return updateAccess(fName, username, string(password))
}

// testWithPassword asks for a password on the terminal, checks it against
// username in the access file fName, and says OK if it matches.
func testWithPassword(stdout, stderr io.Writer, fName, username string) error {
	fmt.Fprintf(stdout, "Enter a password:\n")
	password, err := readPassword()
	if err != nil {
		return wsfn.IOError(err)
	}
	older, err := testAccess(fName, username, string(password))
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "OK\n")
	if older {
		fmt.Fprintf(stderr, "note: the hash of %s was made with older settings than this version uses; set the password again to store it with the current ones: webaccess update %s %s\n", username, fName, username)
	}
	return nil
}

func main() {
	os.Exit(run(os.Args, os.Stdin, os.Stdout, os.Stderr))
}

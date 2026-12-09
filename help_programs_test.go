package wsfn

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// helpPrograms are the two programs and the topics each is expected to have,
// written out here as an independent check on what is cut from the manuals.
var helpPrograms = map[string][]string{
	"webserver": {"help", "init", "start", "htdocs", "url", "cert_pem", "key_pem", "access", "configuration_file", "http_and_https",
		"static_website", "markdown_web", "cors", "authentication", "tls_and_certbot", "redirects", "content_types", "response_headers",
		"reverse_proxy", "exit_status", "http_status"},
	"webaccess": {"help", "init", "update", "remove", "list", "test", "routes", "access_control", "access_file", "passwords", "exit_status"},
	// wsfn/DR-0022 (webtzconv, v0.1.4): the verbs help, version and license are
	// reserved words in every tool.
	"webtzconv": {"help", "version", "license", "api", "content_negotiation", "behind_a_proxy", "exit_status"},
}

var (
	helpBuildMu  sync.Mutex
	helpBinaries = map[string]string{}
	helpBinDir   string
)

// TestMain removes the directory the test programs were built in.
func TestMain(m *testing.M) {
	code := m.Run()
	if helpBinDir != "" {
		os.RemoveAll(helpBinDir)
	}
	os.Exit(code)
}

// helpBinary builds a program once and returns the path of the binary.
func helpBinary(t *testing.T, name string) string {
	t.Helper()
	helpBuildMu.Lock()
	defer helpBuildMu.Unlock()
	if helpBinDir == "" {
		dir, err := os.MkdirTemp("", "wsfn-help-")
		if err != nil {
			t.Fatal(err)
		}
		helpBinDir = dir
	}
	if bin, ok := helpBinaries[name]; ok {
		return bin
	}
	bin := filepath.Join(helpBinDir, name)
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/"+name).CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %s\n%s", name, err, out)
	}
	helpBinaries[name] = bin
	return bin
}

// runProgram runs a program and returns its exit code, stdout and stderr.
func runProgram(t *testing.T, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(helpBinary(t, name), args...)
	var out, eout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &eout
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String(), eout.String()
	case errors.As(err, &exitErr):
		return exitErr.ExitCode(), out.String(), eout.String()
	}
	t.Fatal(err)
	return -1, "", ""
}

// indexNames returns the topic names in a program's index: the first field of
// every line that is not a header line.
func indexNames(index string) []string {
	var names []string
	for _, line := range strings.Split(strings.TrimSuffix(index, "\n"), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		names = append(names, strings.Fields(line)[0])
	}
	return names
}

// pageBody returns a manual page from its "# NAME" heading on, leaving out the
// three header lines, whose version and hash change with every release.
func pageBody(page string) string {
	if i := strings.Index(page, "\n# NAME\n"); i >= 0 {
		return page[i:]
	}
	return page
}

// TestHelpFlagPrintsTheManual checks -help alone is the whole manual, exit 0,
// and so is the help verb.
func TestHelpFlagPrintsTheManual(t *testing.T) {
	for name := range helpPrograms {
		for _, args := range [][]string{{"-help"}, {"help"}} {
			code, out, eout := runProgram(t, name, args...)
			if code != 0 || eout != "" || !strings.HasPrefix(out, "% "+name+"("+"1) "+name+" user manual") || !strings.Contains(out, "\n# NAME\n") {
				t.Errorf("%s %v: expected the manual and exit 0, got %d, %q", name, args, code, out[:min(len(out), 80)])
			}
		}
	}
}

// TestHelpTopicsListing checks the index of every program, by -help topics and
// by the help verb: exit 0, the topics it is expected to have in manual order.
func TestHelpTopicsListing(t *testing.T) {
	for name, want := range helpPrograms {
		for _, args := range [][]string{{"-help", "topics"}, {"help", "topics"}} {
			code, out, eout := runProgram(t, name, args...)
			if code != 0 || eout != "" {
				t.Errorf("%s %v: expected exit 0 and nothing on stderr, got %d, %q", name, args, code, eout)
			}
			if got := indexNames(out); strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("%s %v: unexpected topics\n got  %v\n want %v", name, args, got, want)
			}
			if !strings.HasPrefix(out, "# "+name+" help topics.") {
				t.Errorf("%s %v: expected the index header, got %q", name, args, out[:min(len(out), 60)])
			}
		}
	}
}

// TestHelpTopicPages checks every topic prints a page, by -help TOPIC and by
// the help verb: exit 0, the manual's header lines with the topic in the page
// name and the program's own version and hash, and the sections of a page.
func TestHelpTopicPages(t *testing.T) {
	for name, topics := range helpPrograms {
		_, version, _ := runProgram(t, name, "-version")
		fields := strings.Fields(version) // name version hash
		if len(fields) < 3 {
			t.Fatalf("%s -version: unexpected %q", name, version)
		}
		for _, topic := range topics {
			for _, args := range [][]string{{"-help", topic}, {"help", topic}} {
				code, out, eout := runProgram(t, name, args...)
				if code != 0 || eout != "" {
					t.Errorf("%s %v: expected exit 0, got %d, %q", name, args, code, eout)
					continue
				}
				first := strings.SplitN(out, "\n", 2)[0]
				want := "% " + name + "-" + topic + "(1) " + name + " user manual | version " + fields[1] + " " + fields[2]
				if first != want {
					t.Errorf("%s %v: expected the first line %q, got %q", name, args, want, first)
				}
				for _, section := range []string{"# NAME", "# SYNOPSIS", "# DESCRIPTION", "# SEE ALSO"} {
					if !strings.Contains(out, "\n"+section+"\n") {
						t.Errorf("%s %v: expected %s", name, args, section)
					}
				}
				if !strings.Contains(out, "# SYNOPSIS\n\n"+name+" ") {
					t.Errorf("%s %v: expected the synopsis to start with the program's name", name, args)
				}
			}
		}
	}
}

// TestHelpUsageErrors checks an unknown topic and a surplus word are usage
// errors for every program: exit 2, nothing on standard output, a message that
// lists the topics.
func TestHelpUsageErrors(t *testing.T) {
	for name, topics := range helpPrograms {
		for _, args := range [][]string{{"-help", "nosuchtopic"}, {"-help", "topics", "extra"}, {"help", "nosuchtopic"}} {
			code, out, eout := runProgram(t, name, args...)
			if code != 2 || out != "" || eout == "" {
				t.Errorf("%s %v: expected exit 2, nothing on stdout and a message, got %d, %q, %q", name, args, code, out, eout)
			}
			if args[1] == "nosuchtopic" && !strings.Contains(eout, topics[len(topics)-1]) {
				t.Errorf("%s %v: expected the message to list the topics, got %q", name, args, eout)
			}
		}
	}
}

// TestHelpExitStatusTopics checks the exit status topic of each program lists
// every exit code the program can return.
func TestHelpExitStatusTopics(t *testing.T) {
	codes := map[string][]string{
		"webserver": {"0", "2", "66", "69", "70", "73", "74", "75", "77", "78"},
		"webaccess": {"0", "1", "2", "66", "70", "73", "74", "77", "78"},
	}
	for name, want := range codes {
		code, out, _ := runProgram(t, name, "-help", "exit_status")
		if code != 0 {
			t.Fatalf("%s: expected exit 0, got %d", name, code)
		}
		for _, c := range want {
			if !strings.Contains(out, "\n"+c+"\n: ") {
				t.Errorf("%s: expected the exit_status topic to list exit code %s", name, c)
			}
		}
	}
}

// TestEveryTopicHasACurrentDocsPage checks that each topic of each program has
// its page in docs/, named NAME-TOPIC.1.md, with the first line of a manual page
// for that topic and the text the program prints today, and that the manual
// itself is docs/NAME.1.md: a topic added, or a manual edited, without
// regenerating the docs (make build) fails here.
func TestEveryTopicHasACurrentDocsPage(t *testing.T) {
	total := 0
	for name, topics := range helpPrograms {
		_, manual, _ := runProgram(t, name, "-help")
		src, err := os.ReadFile(filepath.Join("docs", name+".1.md"))
		switch {
		case err != nil:
			t.Errorf("docs/%s.1.md: expected the manual page, run make build: %v", name, err)
		case pageBody(string(src)) != pageBody(manual):
			t.Errorf("docs/%s.1.md is not what \"%s -help\" prints now; run make build", name, name)
		}
		for _, topic := range topics {
			total++
			fName := filepath.Join("docs", name+"-"+topic+".1.md")
			src, err := os.ReadFile(fName)
			if err != nil {
				t.Errorf("%s: expected a docs page for the topic, run make build: %v", fName, err)
				continue
			}
			page := string(src)
			if !strings.HasPrefix(page, "% "+name+"-"+topic+"(1) "+name+" user manual | version ") {
				t.Errorf("%s: unexpected first line %q", fName, strings.SplitN(page, "\n", 2)[0])
			}
			_, want, _ := runProgram(t, name, "-help", topic)
			if pageBody(page) != pageBody(want) {
				t.Errorf("%s is not what \"%s -help %s\" prints now; run make build", fName, name, topic)
			}
		}
	}
	if total != 39 {
		t.Errorf("expected 39 topics across the programs, counted %d", total)
	}
}

// TestNoStaleTopicPages checks docs/ has no topic page whose topic is gone: a
// renamed or removed topic leaves its old page behind unless the Makefile
// clears them.
func TestNoStaleTopicPages(t *testing.T) {
	for name, topics := range helpPrograms {
		want := map[string]bool{}
		for _, topic := range topics {
			want[topic] = true
		}
		pages, err := filepath.Glob(filepath.Join("docs", name+"-*.1.md"))
		if err != nil {
			t.Fatal(err)
		}
		for _, page := range pages {
			topic := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(page), name+"-"), ".1.md")
			if !want[topic] {
				t.Errorf("%s is a page for a topic %s no longer has", page, name)
			}
		}
	}
}

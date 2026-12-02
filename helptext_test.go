package wsfn

import (
	"regexp"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// webserverVerbs and webaccessVerbs are the verbs the programs accept
// (cmd/webserver and cmd/webaccess). Keep them in step with the programs:
// this test exists so that help text cannot tell a reader to run a verb the
// program does not have, which it once did (webaccess add, webserver auth).
var (
	webserverVerbs = map[string]bool{"help": true, "init": true, "htdocs": true, "url": true, "cert_pem": true, "key_pem": true, "access": true, "start": true}
	webaccessVerbs = map[string]bool{"help": true, "init": true, "update": true, "remove": true, "list": true, "test": true, "routes": true}
)

// manuals are the two manuals, by program.
var manuals = map[string]string{"webserver": WebserverMainHelp, "webaccess": WebaccessMainHelp}

// TestHelpCommandsUseRealVerbs checks every command shown in a code block of
// a manual starts with a verb or an option the program has, and so does every
// entry of its VERBS section.
func TestHelpCommandsUseRealVerbs(t *testing.T) {
	verbs := map[string]map[string]bool{"webserver": webserverVerbs, "webaccess": webaccessVerbs}
	checked := 0
	for program, text := range manuals {
		inFence, inVerbs := false, false
		for i, line := range strings.Split(text, "\n") {
			trimmed := strings.TrimSpace(line)
			// The VERBS section: "verb PARAMETERS", then ": what it does".
			if strings.HasPrefix(line, "# ") {
				inVerbs = strings.HasPrefix(line, "# VERBS")
			} else if inVerbs && trimmed != "" && !strings.HasPrefix(line, ":") && !strings.HasPrefix(line, " ") {
				checked++
				if verb := strings.Fields(trimmed)[0]; !verbs[program][verb] {
					t.Errorf("%s line %d: VERBS lists %q, which is not a verb of %s", program, i+1, verb, program)
				}
			}
			if strings.HasPrefix(trimmed, "~~~") {
				inFence = !inFence
				continue
			}
			if !inFence {
				continue
			}
			fields := strings.Fields(trimmed)
			if len(fields) < 2 {
				continue
			}
			command := fields[0]
			switch command {
			case "{app_name}":
				command = program
			case "webserver", "webaccess":
			default:
				continue
			}
			if strings.HasPrefix(fields[1], "-") {
				continue
			}
			checked++
			if !verbs[command][fields[1]] {
				t.Errorf("%s line %d: %q is not a verb of %s: %s", program, i+1, fields[1], command, trimmed)
			}
		}
	}
	if checked < 30 {
		t.Errorf("expected to check at least 30 commands in the manuals, checked %d; has the parsing broken?", checked)
	}
}

// codeBlocks returns the text of every fenced block of a manual that is tagged
// with a language: ~~~toml, ~~~csv.
func codeBlocks(manual, language string) []string {
	var blocks []string
	var current []string
	in := false
	for _, line := range strings.Split(manual, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case !in && trimmed == "~~~"+language:
			in, current = true, nil
		case in && trimmed == "~~~":
			in = false
			blocks = append(blocks, strings.Join(current, "\n"))
		case in:
			current = append(current, line)
		}
	}
	return blocks
}

// TestHelpTomlExamplesAreRead checks every TOML example in the manuals is TOML
// the programs read: it decodes, and every key in it is one the program knows.
// A name the program does not know is ignored without a word, so an example
// that uses one misleads quietly, and an example that does not decode is plainly
// wrong. The webserver manual's examples are web service configuration; the
// webaccess manual's are access files.
func TestHelpTomlExamplesAreRead(t *testing.T) {
	counts := map[string]int{}
	for program, text := range manuals {
		for i, block := range codeBlocks(text, "toml") {
			counts[program]++
			var md toml.MetaData
			var err error
			if program == "webserver" {
				var ws WebService
				md, err = toml.Decode(block, &ws)
			} else {
				var a Access
				md, err = toml.Decode(block, &a)
			}
			if err != nil {
				t.Errorf("%s toml example %d does not decode: %v\n%s", program, i+1, err, block)
				continue
			}
			if undecoded := md.Undecoded(); len(undecoded) > 0 {
				t.Errorf("%s toml example %d has keys the program does not read: %v\n%s", program, i+1, undecoded, block)
			}
		}
	}
	if counts["webserver"] < 8 || counts["webaccess"] < 1 {
		t.Errorf("expected the manuals to have TOML examples (webserver 8 or more, webaccess 1 or more), found %v", counts)
	}
}

// TestHelpTomlExamplesLoad checks the examples that are whole configurations
// load, with the checks the program makes when it starts.
func TestHelpTomlExamplesLoad(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	loaded := 0
	for i, block := range codeBlocks(WebserverMainHelp, "toml") {
		// Only the examples that do not name files the reader has to have.
		if strings.Contains(block, "access_file") || strings.Contains(block, "redirects_csv") || strings.Contains(block, "cert_pem") {
			continue
		}
		p := writeTemp(t, dir, "example.toml", block+"\n")
		if _, err := LoadWebService(p); err != nil {
			t.Errorf("webserver toml example %d does not load: %v\n%s", i+1, err, block)
		}
		loaded++
	}
	// Eleven examples; the six that name files (access, certificate, redirects)
	// are only decoded, by TestHelpTomlExamplesAreRead.
	if loaded < 5 {
		t.Errorf("expected at least 5 examples to load, loaded %d", loaded)
	}
	for i, block := range codeBlocks(WebaccessMainHelp, "toml") {
		// The access file example has placeholder hashes, which are refused, so
		// check it with the users taken out.
		stripped := regexp.MustCompile(`(?s)\[access\..*`).ReplaceAllString(block, "")
		p := writeTemp(t, dir, "access.toml", stripped+"\n")
		if _, err := LoadAccess(p); err != nil {
			t.Errorf("webaccess toml example %d does not load: %v\n%s", i+1, err, stripped)
		}
	}
}

// TestManualsNameTheTopicsOptions checks each manual says how to list its
// topics and to print one.
func TestManualsNameTheTopicsOptions(t *testing.T) {
	for program, text := range manuals {
		if !strings.Contains(text, "-help topics") || !strings.Contains(text, "-help TOPIC") {
			t.Errorf("%s: expected the manual to name -help topics and -help TOPIC", program)
		}
	}
}

// TestManualsCutIntoTopics checks each manual parses into the topics its
// program is expected to have, in manual order, and no more: a section added to
// the manual and not to the list of sections, or the other way, fails here.
func TestManualsCutIntoTopics(t *testing.T) {
	want := map[string][]string{
		"webserver": {"help", "init", "start", "htdocs", "url", "cert_pem", "key_pem", "access", "configuration_file", "http_and_https",
			"static_website", "markdown_web", "cors", "authentication", "tls_and_certbot", "redirects", "content_types", "response_headers",
			"reverse_proxy", "exit_status", "http_status"},
		"webaccess": {"help", "init", "update", "remove", "list", "test", "routes", "access_control", "access_file", "passwords", "exit_status"},
	}
	sections := map[string][]string{"webserver": WebserverHelpSections, "webaccess": WebaccessHelpSections}
	for program, text := range manuals {
		topics, err := ParseHelpTopics(FmtHelp(text, program, "1.2.3", "2026-01-01", "abc1234"), sections[program])
		if err != nil {
			t.Errorf("%s: the manual does not parse into topics: %v", program, err)
			continue
		}
		var got []string
		for _, topic := range topics {
			got = append(got, topic.Name)
			if topic.Summary == "" {
				t.Errorf("%s: the topic %s has no summary", program, topic.Name)
			}
		}
		if strings.Join(got, " ") != strings.Join(want[program], " ") {
			t.Errorf("%s: unexpected topics\n got  %v\n want %v", program, got, want[program])
		}
	}
}

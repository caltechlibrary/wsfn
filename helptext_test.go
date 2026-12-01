package wsfn

import (
	"strings"
	"testing"
)

// webserverVerbs and webaccessVerbs are the verbs the programs accept
// (cmd/webserver and cmd/webaccess). Keep them in step with the programs:
// this test exists so that help text cannot tell a reader to run a verb the
// program does not have, which it once did (webaccess add, webserver auth).
var (
	webserverVerbs = map[string]bool{"help": true, "init": true, "htdocs": true, "url": true, "cert_pem": true, "key_pem": true, "access": true, "start": true}
	webaccessVerbs = map[string]bool{"help": true, "init": true, "update": true, "remove": true, "list": true, "test": true, "routes": true}
)

// TestHelpCommandsUseRealVerbs checks every command shown in a code block of
// the help text starts with a verb or an option the program has.
func TestHelpCommandsUseRealVerbs(t *testing.T) {
	programs := []struct {
		program string
		texts   map[string]string
	}{
		{"webserver", map[string]string{
			"WebserverMainHelp": WebserverMainHelp, "WebserverConfigFileTopicHelp": WebserverConfigFileTopicHelp,
			"WebserverReverseProxyTopicHelp": WebserverReverseProxyTopicHelp, "WebserverStaticWebsiteTopicHelp": WebserverStaticWebsiteTopicHelp,
			"WebserverStaticWithApiTopicHelp": WebserverStaticWithApiTopicHelp, "WebserverTlsTopicHelp": WebserverTlsTopicHelp,
			"WebserverAuthTopicHelp": WebserverAuthTopicHelp, "WebserverCorsTopicHelp": WebserverCorsTopicHelp,
			"WebserverRedirectsTopicHelp": WebserverRedirectsTopicHelp, "WebserverMarkdownWebTopicHelp": WebserverMarkdownWebTopicHelp,
		}},
		{"webaccess", map[string]string{
			"WebaccessMainHelp": WebaccessMainHelp, "WebaccessAccessControlTopicHelp": WebaccessAccessControlTopicHelp,
			"WebaccessUsersTopicHelp": WebaccessUsersTopicHelp, "WebaccessEncryptionTopicHelp": WebaccessEncryptionTopicHelp,
			"WebaccessConfigTopicHelp": WebaccessConfigTopicHelp,
		}},
	}
	verbs := map[string]map[string]bool{"webserver": webserverVerbs, "webaccess": webaccessVerbs}
	checked := 0
	for _, p := range programs {
		for name, text := range p.texts {
			inFence, inVerbs := false, false
			for i, line := range strings.Split(text, "\n") {
				trimmed := strings.TrimSpace(line)
				// The VERBS section of a main help: "verb PARAMETERS", then ": what it does".
				if strings.HasPrefix(line, "# ") {
					inVerbs = strings.HasPrefix(line, "# VERBS")
				} else if inVerbs && trimmed != "" && !strings.HasPrefix(line, ":") && !strings.HasPrefix(line, " ") {
					checked++
					if verb := strings.Fields(trimmed)[0]; !verbs[p.program][verb] {
						t.Errorf("%s line %d: VERBS lists %q, which is not a verb of %s", name, i+1, verb, p.program)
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
					command = p.program
				case "webserver", "webaccess":
				default:
					continue
				}
				if strings.HasPrefix(fields[1], "-") {
					continue
				}
				checked++
				if !verbs[command][fields[1]] {
					t.Errorf("%s line %d: %q is not a verb of %s: %s", name, i+1, fields[1], command, trimmed)
				}
			}
		}
	}
	if checked < 20 {
		t.Errorf("expected to check at least 20 commands in the help text, checked %d; has the parsing broken?", checked)
	}
}

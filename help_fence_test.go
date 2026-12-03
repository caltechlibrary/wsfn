package wsfn

import (
	"strings"
	"testing"
)

// Tests for help topics that contain a code block. A line that starts with
// "# " inside a fenced block (a shell comment, "# certbot sets ...") is not a
// heading: the manual was cut there, so "webserver help TLS AND CERTBOT" and its
// docs page stopped in the middle of a bash example and lost the sections after
// it.

// TestHelpSectionsIgnoreHeadingsInsideCodeFences checks a "# " line in a fenced
// block stays in the section, for both kinds of fence, for a longer fence that
// holds a shorter one, and for a fence that is never closed.
func TestHelpSectionsIgnoreHeadingsInsideCodeFences(t *testing.T) {
	manual := strings.Join([]string{
		"% app(1) 1.0 2026-01-01",
		"% author",
		"% 2026-01-01",
		"",
		"# ONE",
		"",
		"intro",
		"",
		"~~~bash",
		"# a comment",
		"echo more",
		"~~~",
		"",
		"after tilde fence",
		"",
		"```",
		"# another comment",
		"```",
		"",
		"after backtick fence",
		"",
		"````",
		"~~~",
		"# inside both",
		"~~~",
		"# still inside the longer fence",
		"````",
		"",
		"tail of one",
		"",
		"# TWO",
		"",
		"second section",
		"",
		"```",
		"# never closed",
		"still in two",
	}, "\n")
	topics, err := ParseHelpTopics(manual, []string{"ONE", "TWO"})
	if err != nil {
		t.Fatal(err)
	}
	if len(topics) != 2 {
		t.Fatalf("expected the two sections, got %d topics: %+v", len(topics), topics)
	}
	one, two := topics[0].Text, topics[1].Text
	for _, want := range []string{"# a comment", "echo more", "after tilde fence", "# another comment", "after backtick fence", "# inside both", "# still inside the longer fence", "tail of one"} {
		if !strings.Contains(one, want) {
			t.Errorf("section ONE lost %q:\n%s", want, one)
		}
	}
	if strings.Contains(one, "second section") {
		t.Errorf("section ONE runs into TWO:\n%s", one)
	}
	for _, want := range []string{"second section", "# never closed", "still in two"} {
		if !strings.Contains(two, want) {
			t.Errorf("section TWO lost %q (a fence never closed holds the rest of the manual):\n%s", want, two)
		}
	}
}

// TestHelpFencesCloseOnlyWhenTheyShould checks the rules of a closing fence one
// at a time: it must be of the same character, at least as long, with nothing
// after it; a fence may be indented. Each manual below has a "# trap" line that
// is a heading only if the fence was wrongly closed before it.
func TestHelpFencesCloseOnlyWhenTheyShould(t *testing.T) {
	tests := map[string][]string{
		"a shorter fence of the same character does not close":  {"````", "```", "# trap", "````"},
		"a fence with text after it does not close":             {"```", "```go", "# trap", "```"},
		"the other fence character does not close":              {"```", "~~~", "# trap", "```"},
		"the other fence character does not close, tildes open": {"~~~", "```", "# trap", "~~~"},
		"an indented fence is a fence":                          {"  ```", "# trap", "  ```"},
		"an indented closing fence closes":                      {"```", "  ```"},
		"a longer closing fence closes":                         {"```", "# comment", "`````"},
	}
	for name, fence := range tests {
		lines := append([]string{"# ONE", "", "start"}, fence...)
		lines = append(lines, "", "end of one", "", "# TWO", "", "second")
		topics, err := ParseHelpTopics(strings.Join(lines, "\n"), []string{"ONE", "TWO"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(topics) != 2 {
			t.Errorf("%s: expected 2 topics, got %d (%+v)", name, len(topics), topics)
			continue
		}
		hasTrap := strings.Contains(strings.Join(fence, "\n"), "# trap")
		switch {
		case hasTrap && !strings.Contains(topics[0].Text, "# trap"):
			t.Errorf("%s: the fence was closed too early, section ONE lost the trap line:\n%s", name, topics[0].Text)
		case !strings.Contains(topics[0].Text, "end of one"):
			// A fence that was never closed would hold the rest of the manual,
			// and "end of one" would still be in ONE, so this is about TWO.
			t.Errorf("%s: section ONE lost its end:\n%s", name, topics[0].Text)
		}
	}
	// The fences that close must let the next heading start a section: a
	// closing fence that is not recognised would swallow section TWO.
	for _, name := range []string{"an indented closing fence closes", "a longer closing fence closes"} {
		fence := tests[name]
		lines := append([]string{"# ONE", "", "start"}, fence...)
		lines = append(lines, "", "end of one", "", "# TWO", "", "second")
		topics, _ := ParseHelpTopics(strings.Join(lines, "\n"), []string{"ONE", "TWO"})
		if len(topics) == 2 && strings.Contains(topics[0].Text, "second") {
			t.Errorf("%s: the fence was not closed, so section TWO was swallowed into ONE", name)
		}
	}
}

// TestHelpTopicsHaveBalancedCodeFences checks no topic of either program ends
// inside a code block: a page cut in the middle of one has an odd number of
// fence lines.
func TestHelpTopicsHaveBalancedCodeFences(t *testing.T) {
	sections := map[string][]string{"webserver": WebserverHelpSections, "webaccess": WebaccessHelpSections}
	for program, text := range manuals {
		topics, err := ParseHelpTopics(FmtHelp(text, program, "1.2.3", "2026-01-01", "abc1234"), sections[program])
		if err != nil {
			t.Fatalf("%s: %v", program, err)
		}
		for _, topic := range topics {
			fences := 0
			for _, line := range strings.Split(topic.Text, "\n") {
				if strings.HasPrefix(line, "~~~") || strings.HasPrefix(line, "```") {
					fences++
				}
			}
			if fences%2 != 0 {
				t.Errorf("%s: the topic %s has %d fence lines, so it ends inside a code block", program, topic.Name, fences)
			}
		}
	}
}

// TestTLSTopicHasItsLastSections checks the TLS AND CERTBOT topic, the one
// that was cut, runs to its end.
func TestTLSTopicHasItsLastSections(t *testing.T) {
	topics, err := ParseHelpTopics(FmtHelp(manuals["webserver"], "webserver", "1.2.3", "2026-01-01", "abc1234"), WebserverHelpSections)
	if err != nil {
		t.Fatal(err)
	}
	for _, topic := range topics {
		if topic.Name != "tls_and_certbot" {
			continue
		}
		for _, want := range []string{"Getting a certificate with webserver running", "## Not provided", "redirect_to_https"} {
			if !strings.Contains(topic.Text, want) {
				t.Errorf("the tls_and_certbot topic is cut short: it lacks %q", want)
			}
		}
		return
	}
	t.Error("no tls_and_certbot topic")
}

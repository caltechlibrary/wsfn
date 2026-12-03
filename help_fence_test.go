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

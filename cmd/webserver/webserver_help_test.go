package main

import (
	"strings"
	"testing"

	"github.com/caltechlibrary/wsfn"
)

// helpTopics returns the topic names a main help lists under TOPICS.
func helpTopics(mainHelp string) []string {
	var topics []string
	inTopics := false
	for _, line := range strings.Split(mainHelp, "\n") {
		switch {
		case strings.HasPrefix(line, "# TOPICS"):
			inTopics = true
		case !inTopics, strings.TrimSpace(line) == "", strings.HasPrefix(line, "Available"), strings.HasPrefix(line, "Use "):
		case strings.HasPrefix(line, "#"):
			inTopics = false
		default:
			if fields := strings.Fields(line); len(fields) > 0 {
				topics = append(topics, fields[0])
			}
		}
	}
	return topics
}

// TestWebserverHelpTopicsOpen checks every topic the main help lists can be
// opened, by "help TOPIC" and by "-help TOPIC", and says what it is.
func TestWebserverHelpTopicsOpen(t *testing.T) {
	topics := helpTopics(wsfn.WebserverMainHelp)
	if len(topics) < 8 {
		t.Fatalf("expected the main help to list at least 8 topics, got %v", topics)
	}
	for _, topic := range topics {
		for _, args := range [][]string{{"help", topic}, {"-help", topic}} {
			code, out, eout := runWebserver(args...)
			if code != 0 {
				t.Errorf("%v: expected exit 0, got %d (%s)", args, code, strings.TrimSpace(eout))
				continue
			}
			if !strings.Contains(out, "# NAME") || !strings.Contains(out, "# SEE ALSO") && !strings.Contains(out, "# DESCRIPTION") {
				t.Errorf("%v: expected a manual page, got %q", args, out[:min(len(out), 80)])
			}
		}
	}
}

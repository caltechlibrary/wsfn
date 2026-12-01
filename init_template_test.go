package wsfn

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// uncommented returns the template with every commented-out setting switched
// on: a line that starts with # and whose next character is not a space is a
// setting ("#access_file = ..."), where an ordinary comment is "# text".
func uncommented(template string) string {
	setting := regexp.MustCompile(`^#([^ #\n].*)$`)
	var lines []string
	for _, line := range strings.Split(template, "\n") {
		if m := setting.FindStringSubmatch(line); m != nil {
			line = m[1]
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// TestInitTemplateIsHonest checks the file "webserver init" writes tells the
// truth: the file loads as it is, and with every commented-out setting turned
// on it loads too, and every key in it is one the program reads. A key the
// program does not know is ignored without a word, so a template that names
// one (redirects_file for redirects_csv, content_types_file, which never
// existed) misleads quietly; the TOML decoder's own list of undecoded keys is
// what shows it.
func TestInitTemplateIsHonest(t *testing.T) {
	template := string(DefaultInit())
	dir := t.TempDir()
	t.Chdir(dir)
	// The files the template names.
	os.WriteFile(filepath.Join(dir, "access.toml"), []byte("auth_type = \"basic\"\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "redirects.csv"), []byte("/old/,/new/\n"), 0o644)

	for name, src := range map[string]string{"as written": template, "every setting turned on": uncommented(template)} {
		var ws WebService
		md, err := toml.Decode(src, &ws)
		if err != nil {
			t.Errorf("%s: the template does not decode: %v", name, err)
			continue
		}
		if undecoded := md.Undecoded(); len(undecoded) > 0 {
			t.Errorf("%s: the template names keys the program does not read: %v", name, undecoded)
		}
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".toml")
		os.WriteFile(p, []byte(src), 0o644)
		if _, err := LoadWebService(p); err != nil {
			t.Errorf("%s: the template does not load: %v", name, err)
		}
	}
}

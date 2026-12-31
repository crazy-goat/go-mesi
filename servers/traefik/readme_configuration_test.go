package traefik

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestREADMEConfigurationOptions(t *testing.T) {
	data, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(data), "\n## Configuration Options\n")
	if !ok {
		t.Fatal("general options table must have a top-level Configuration Options heading, not be nested under a cache backend")
	}
	section, _, _ = strings.Cut(section, "\n#")
	table := regexp.MustCompile("(?m)(?:^\\|[^\n]*\n?)+").FindString(section)

	t.Run("general options section", func(t *testing.T) {
		_, rows, _ := strings.Cut(table, "\n")
		separator, _, _ := strings.Cut(rows, "\n")
		if !regexp.MustCompile("^\\|(?:[ \t]*:?-+:?[ \t]*\\|){4}[ \t]*$").MatchString(separator) {
			t.Fatal("general options table must have a four-column Markdown header separator")
		}
		if !regexp.MustCompile("(?m)^\\| *`?maxDepth`? *\\|").MatchString(table) {
			t.Error("Configuration Options section must contain the general options table")
		}
	})

	t.Run("blockPrivateIPs row", func(t *testing.T) {
		row := regexp.MustCompile("(?m)^\\| *`?blockPrivateIPs`? *\\| *`?bool`? *\\| *`?true`? *\\|([^\\n]+)\\| *$").FindStringSubmatch(table)
		if row == nil {
			t.Fatal("configuration table must document blockPrivateIPs with type bool and default true")
		}
		for _, caveat := range []string{"Yaegi", "dial-time", "not enforced", "allowedHosts"} {
			if !strings.Contains(row[1], caveat) {
				t.Errorf("blockPrivateIPs description must include %q", caveat)
			}
		}
	})
}

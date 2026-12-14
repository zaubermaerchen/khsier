package khsier

// This file keeps the README's documented values and identifiers in step with
// the spec. It does not pin prose.

import (
	"os"
	"strings"
	"testing"
)

func TestREADMEDocumentsSpecFixedValues(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, want := range []string{
		"`backpressure`",
		"`schema_version`",
		"`capabilities`",
		"priority",
		"events_fd",
		"200 ms",
		"FD_CLOEXEC",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("README is missing %q", want)
		}
	}
}

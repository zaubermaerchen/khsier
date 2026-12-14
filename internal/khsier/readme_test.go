package khsier

// This file keeps the README's documented event-output and description contract in step with the spec.

import (
	"os"
	"strings"
	"testing"
)

func TestREADMEDocumentsBackpressureProfile(t *testing.T) {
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
	} {
		if !strings.Contains(text, want) {
			t.Errorf("README is missing %q", want)
		}
	}
}

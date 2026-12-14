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

func TestREADMEDocumentsDefaultStderrAndDiagnostics(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, want := range []string{
		"200 ms",
		"Go runtime",
		"discard a final line that does not end in a newline",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("README is missing %q", want)
		}
	}
}

func TestREADMEDocumentsEventsFDCloexec(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	if !strings.Contains(text, "FD_CLOEXEC") {
		t.Error("README is missing \"FD_CLOEXEC\"")
	}
}

package khsier_test

// This file guards release provenance and the Homebrew automation contract.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func releaseWorkflow(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	// Windows checkouts can use CRLF without changing the workflow contract.
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

func releaseJob(t *testing.T, workflow, name string) string {
	t.Helper()
	match := regexp.MustCompile(`(?ms)^  ` + name + `:
(.*?)(?:^  [a-z][a-z_-]*:
|\z)`).FindStringSubmatch(workflow)
	if match == nil {
		t.Fatalf("missing %s job", name)
	}
	return match[1]
}

func TestHomebrewReleaseWorkflowContract(t *testing.T) {
	job := releaseJob(t, releaseWorkflow(t), "homebrew")
	for _, required := range []string{
		"    if: github.event_name == 'push' && startsWith(github.ref, 'refs/tags/v') && needs.prepare.outputs.homebrew-eligible == 'true'\n",
		"    needs:\n      - prepare\n      - release\n",
		"    permissions:\n      contents: read\n",
		"      formula: khsier\n",
		"      tag: ${{ needs.prepare.outputs.version }}\n",
		"      app-id: ${{ vars.HOMEBREW_TAP_APP_ID }}\n",
		"    secrets:\n      app-private-key: ${{ secrets.HOMEBREW_TAP_APP_PRIVATE_KEY }}\n",
	} {
		if !strings.Contains(job, required) {
			t.Errorf("Homebrew caller missing contract: %q", required)
		}
	}
	pin := regexp.MustCompile(`(?m)^    uses: zaubermaerchen/homebrew-tap/\.github/workflows/update-formula\.yml@(main|[a-f0-9]{40})$`).FindStringSubmatch(job)
	if pin == nil {
		t.Fatal("Homebrew caller must use the tap's common workflow")
	}
	if !strings.Contains(job, "      automation-ref: "+pin[1]+"\n") {
		t.Error("common workflow and automation checkout must use the same revision")
	}
	for _, forbidden := range []string{"always()", "contents: write", "pull-requests: write", "    steps:", "    runs-on:", "secrets: inherit"} {
		if strings.Contains(job, forbidden) {
			t.Errorf("Homebrew caller must not include %q", forbidden)
		}
	}
}

func TestReleasePrepareHomebrewEligibility(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("release preparation runs Bash on Ubuntu")
	}
	workflow := releaseWorkflow(t)
	if !strings.Contains(workflow, "      homebrew-eligible: ${{ steps.version.outputs.homebrew-eligible }}\n") {
		t.Error("prepare must expose Homebrew eligibility to downstream jobs")
	}
	script := regexp.MustCompile(`(?ms)^        run: \|\n(.*?)(?:\n  test:\n)`).FindStringSubmatch(workflow)
	if script == nil {
		t.Fatal("release preparation script not found")
	}
	for _, tc := range []struct {
		tag, event, version, eligible string
	}{
		{"v1.2.3", "push", "v1.2.3", "true"},
		{"v1.2.3-alpha", "push", "v1.2.3-alpha", "false"},
		{"v1.2.3+build", "push", "v1.2.3+build", "false"},
		{"v1.2.3", "pull_request", "snapshot", "false"},
	} {
		t.Run(tc.event+"/"+tc.tag, func(t *testing.T) {
			outputPath := filepath.Join(t.TempDir(), "output")
			command := exec.Command("bash", "-c", script[1])
			command.Env = append(os.Environ(), "GITHUB_EVENT_NAME="+tc.event, "GITHUB_REF_NAME="+tc.tag, "GITHUB_OUTPUT="+outputPath)
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("prepare script failed: %v\n%s", err, output)
			}
			output, err := os.ReadFile(outputPath)
			if err != nil {
				t.Fatal(err)
			}
			want := "version=" + tc.version + "\nhomebrew-eligible=" + tc.eligible + "\n"
			if string(output) != want {
				t.Fatalf("prepare output = %q, want %q", output, want)
			}
		})
	}
}

func TestReleaseProvenance(t *testing.T) {
	workflow := releaseWorkflow(t)
	attest, release := releaseJob(t, workflow, "attest"), releaseJob(t, workflow, "release")
	for _, permission := range []string{"id-token: write", "attestations: write"} {
		if !strings.Contains(attest, permission) || strings.Count(workflow, permission) != 1 {
			t.Errorf("only the attestation job should grant %s", permission)
		}
	}
	if !strings.Contains(workflow, "\npermissions:\n  contents: read\n") || strings.Count(workflow, "contents: write") != 1 || !strings.Contains(release, "contents: write") {
		t.Error("PR builds must be read-only and signing must be separate from publication")
	}
	for _, name := range []string{"prepare", "test", "build"} {
		if strings.Contains(releaseJob(t, workflow, name), ": write") {
			t.Errorf("PR job %s must be read-only", name)
		}
	}
	for _, required := range []string{
		"    if: github.event_name == 'push' && startsWith(github.ref, 'refs/tags/v')\n",
		"      - build\n",
		"uses: actions/attest@",
		"subject-checksums: release/SHA256SUMS",
	} {
		if !strings.Contains(attest, required) {
			t.Errorf("attestation job missing %q", required)
		}
	}
	if !strings.Contains(release, "      - attest\n") || !strings.Contains(release, "needs.attest.outputs.checksums") ||
		strings.Contains(attest+release, "continue-on-error: true") || strings.Contains(release, "always()") {
		t.Error("publication must depend on successful attestation and consume its checksums")
	}
}

func TestReleaseActionPins(t *testing.T) {
	data, err := os.ReadFile(".github/workflows/actions.lock")
	if err != nil {
		t.Fatal(err)
	}
	lock := strings.ReplaceAll(string(data), "\r\n", "\n")
	_, entries, _ := strings.Cut(lock, "    '.github/workflows/release.yml':\n")
	entries, _, _ = strings.Cut(entries, "\ndependencies:")
	commit := regexp.MustCompile(`(?m)^        commit: 'sha1-[a-f0-9]{40}'$`)
	for _, line := range strings.Split(releaseWorkflow(t), "\n") {
		_, ref, ok := strings.Cut(line, "uses: actions/")
		if !ok {
			continue
		}
		key := "'actions/" + ref + "'"
		_, dep, _ := strings.Cut(lock, "    "+key+":\n")
		dep, _, _ = strings.Cut(dep, "\n    '")
		if !strings.Contains(entries, "- "+key) || !commit.MatchString(dep) {
			t.Errorf("release action %s is missing its commit pin in actions.lock", key)
		}
	}
}

// Exercise the actual Linux runner scripts without signing or publishing.
func TestReleaseArchiveHandoff(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("release scripts use GNU find and sha256sum on Ubuntu")
	}
	workflow := releaseWorkflow(t)
	step := func(name string) string {
		t.Helper()
		_, rest, found := strings.Cut(workflow, "      - name: "+name+"\n")
		body, _, _ := strings.Cut(rest, "\n      - name:")
		_, script, ok := strings.Cut(body, "        run: |\n")
		if !found || !ok {
			t.Fatalf("missing release script %q", name)
		}
		return script
	}
	validate := step("Validate archives and create checksums")
	verify := step("Verify attested archives")
	dir := t.TempDir()
	output := filepath.Join(dir, "output")
	run := func(script, sums string, wantSuccess bool) {
		t.Helper()
		cmd := exec.Command("bash", "-c", script)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "VERSION=v1.2.3", "GITHUB_OUTPUT="+output, "CHECKSUMS="+sums)
		if out, err := cmd.CombinedOutput(); (err == nil) != wantSuccess {
			t.Fatalf("want success=%t, got %v\n%s", wantSuccess, err, out)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "release"), 0755); err != nil {
		t.Fatal(err)
	}
	var archive string
	for _, suffix := range []string{
		"linux_amd64.tar.gz", "linux_arm64.tar.gz", "linux_armv6.tar.gz",
		"darwin_amd64.tar.gz", "darwin_arm64.tar.gz", "windows_amd64.zip", "windows_arm64.zip",
	} {
		archive = "khsier_v1.2.3_" + suffix
		if !strings.Contains(workflow, `"release/khsier_${VERSION}_`+suffix+`"`) {
			t.Errorf("publication missing %s", suffix)
		}
		if err := os.WriteFile(filepath.Join(dir, "release", archive), []byte(suffix), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run(validate, "", true)
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	sums := strings.TrimSuffix(strings.TrimPrefix(string(data), "checksums<<EOF\n"), "\nEOF\n")
	if strings.Count(sums, "\n") != 6 {
		t.Fatalf("expected seven checksums: %q", sums)
	}
	manifest := filepath.Join(dir, "release", "SHA256SUMS")
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	run(verify, "", false)
	run(verify, sums, true)
	path := filepath.Join(dir, "release", archive)
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	run(verify, sums, false)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	run(validate, "", false)
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `matomoUrl: https://analytics.example.test/metrics.v2/matomo.php/
siteId: 9
pageId: '4'
instagramUserId: '5'
`
const external = `audienceId: '6'
imageHash: bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
`

func readFixture(name string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join("../../../examples/paid-acquisition", name))
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")), err
}

func TestGuardedCopies(t *testing.T) {
	for _, variant := range []string{"base", "googleads-images", "meta-external"} {
		t.Run(variant, func(t *testing.T) {
			data := sample
			want := 10
			if variant == "meta-external" {
				data += external
				want += 2
			}
			files, changes, err := assemble(readFixture, variant, []byte(data))
			if err != nil || len(changes) != want {
				t.Fatalf("expected %d substitutions, got %d (%v)", want, len(changes), err)
			}
			dir := filepath.Join(t.TempDir(), "copy")
			if err := writeCopy(dir, files); err != nil {
				t.Fatal(err)
			}
			if err := verify(dir, files); err != nil {
				t.Fatal(err)
			}
			if writeCopy(dir, files) == nil {
				t.Fatal("overwrote existing directory")
			}
			matomo := string(files["matomo.agoraform.yaml"])
			if !strings.Contains(matomo, "siteId: 9") || !strings.Contains(matomo, "matomoUrl: 'https://analytics.example.test/metrics.v2/matomo.php/'") {
				t.Fatal("missing Matomo substitutions")
			}
			meta := string(files["meta.agoraform.yaml"])
			if strings.Count(meta, "pageId: '4'") != 4 || strings.Count(meta, "instagramUserId: '5'") != 4 {
				t.Fatal("missing creative substitutions")
			}
			if variant == "meta-external" && (!strings.Contains(meta, "id: '6'") || !strings.Contains(meta, "imageHash: '"+strings.Repeat("b", 32)+"'")) {
				t.Fatal("missing external substitutions")
			}
			for _, name := range []string{"assets/demo.mp4", "googleads.agoraform.yaml", "meta.agoraform.yaml", "matomo.agoraform.yaml", "providers.agoraform.yaml", "extra.agoraform.yaml"} {
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, []byte("unexpected"), 0600); err != nil {
					t.Fatal(err)
				}
				if verify(dir, files) == nil {
					t.Errorf("accepted edit to %s", name)
				}
				if original, ok := files[name]; ok {
					if err := os.WriteFile(path, original, 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func TestRejectSubstitutions(t *testing.T) {
	for i, data := range []string{
		sample + "status: ACTIVE", sample + "pageId: 7", sample + "---\nstatus: ACTIVE", sample + external, sample + "customerId: 7",
		strings.Replace(sample, "https://", "http://", 1),
		strings.Replace(sample, "analytics", "user@analytics", 1),
		strings.Replace(sample, "metrics.v2", "metrics?x=1", 1),
		strings.Replace(sample, "metrics.v2", "metrics#fragment", 1),
		strings.Replace(sample, "metrics.v2", "metrics'break", 1),
		strings.Replace(sample, "metrics.v2", ".", 1),
		strings.Replace(sample, "metrics.v2", "..", 1),
		strings.Replace(sample, "siteId: 9", "siteId: -1", 1),
		strings.Replace(sample, "'4'", "[4]", 1),
	} {
		if _, err := substitutions([]byte(data), false); err == nil {
			t.Errorf("accepted case %d", i)
		}
	}
	if _, err := substitutions([]byte(sample), true); err == nil {
		t.Error("missing external fields accepted")
	}
}

func TestRejectUnsafeSource(t *testing.T) {
	for _, replacement := range []string{"status: ACTIVE", ""} {
		read := func(name string) ([]byte, error) {
			b, err := readFixture(name)
			return bytes.Replace(b, []byte("status: PAUSED"), []byte(replacement), 1), err
		}
		files, _, err := assemble(read, "base", []byte(sample))
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(t.TempDir(), "unsafe")
		if err := writeCopy(dir, files); err != nil {
			t.Fatal(err)
		}
		if verify(dir, files) == nil {
			t.Fatal("accepted unsafe serving status")
		}
	}
}

func TestPrivatePaths(t *testing.T) {
	t.Chdir("../../..")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if outside("relative") || outside(filepath.Join(cwd, "values.yaml")) {
		t.Fatal("accepted checkout path")
	}
	if !outside(filepath.Join(t.TempDir(), "private")) {
		t.Fatal("rejected temporary path")
	}
}

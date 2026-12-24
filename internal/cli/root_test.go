package cli_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/dziblo-music/agoraform/internal/cli"
)

func TestRootHelp(t *testing.T) {
	t.Parallel()

	streams, stdout, stderr := testStreams()
	code := cli.ExecuteWith(streams, []string{"--help"})
	if code != cli.ExitOK {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, cli.ExitOK, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	out := stdout.String()
	for _, want := range []string{"agoraform", "validate", "plan", "apply", "destroy", "import"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help output missing %q:\n%s", want, out)
		}
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()

	streams, stdout, stderr := testStreams()
	code := cli.ExecuteWith(streams, []string{"--version"})
	if code != cli.ExitOK {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, cli.ExitOK, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}

	got := strings.TrimSpace(stdout.String())
	if got != cli.Version {
		t.Fatalf("version = %q, want %q", got, cli.Version)
	}
	if strings.HasPrefix(got, "v") {
		t.Fatalf("version %q must be SemVer 2.0 without a v prefix", got)
	}
}

func TestImportRequiresArguments(t *testing.T) {
	t.Parallel()

	streams, _, stderr := testStreams()
	code := cli.ExecuteWith(streams, []string{"import"})
	if code != cli.ExitUsage {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, cli.ExitUsage, stderr.String())
	}
}

func TestUnknownCommand(t *testing.T) {
	t.Parallel()

	streams, _, stderr := testStreams()
	code := cli.ExecuteWith(streams, []string{"does-not-exist"})
	if code != cli.ExitUsage {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, cli.ExitUsage, stderr.String())
	}
	if !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("stderr = %q, want unknown command message", stderr.String())
	}
}

func TestSubcommandHelp(t *testing.T) {
	t.Parallel()

	streams, stdout, stderr := testStreams()
	code := cli.ExecuteWith(streams, []string{"plan", "--help"})
	if code != cli.ExitOK {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, cli.ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "plan") {
		t.Fatalf("help output missing plan:\n%s", stdout.String())
	}
}

func testStreams() (cli.IOStreams, *bytes.Buffer, *bytes.Buffer) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	return cli.IOStreams{
		In:     strings.NewReader(""),
		Out:    stdout,
		ErrOut: stderr,
	}, stdout, stderr
}

// CLI tests opt into provider configuration with synthetic values only.
func TestMain(m *testing.M) {
	for _, key := range strings.Fields(`MATOMO_URL MATOMO_SITE_ID MATOMO_CONTAINER_ID MATOMO_TOKEN_AUTH
	GOOGLE_ADS_CLIENT_ID GOOGLE_ADS_CLIENT_SECRET GOOGLE_ADS_CUSTOMER_ID GOOGLE_ADS_LOGIN_CUSTOMER_ID GOOGLE_ADS_DEVELOPER_TOKEN GOOGLE_ADS_REFRESH_TOKEN
	META_ACCESS_TOKEN META_AD_ACCOUNT_ID`) {
		if err := os.Unsetenv(key); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}

package connect

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/arthurwdev/lab4app-ssh-menu/internal/sshconfig"
)

var testHost = sshconfig.Host{
	Alias: "vuepay-gw", HostName: "10.30.0.36", User: "vueadmin",
	VPN: true, VPNName: "OpenVPN Vuepay",
}

// fakeRunner returns a Runner that plays back one (stderr, exit code) pair
// per call and counts the calls.
func fakeRunner(calls *int, results ...struct {
	stderr string
	code   int
}) Runner {
	return func(args []string, stderr io.Writer) (int, error) {
		r := results[min(*calls, len(results)-1)]
		*calls++
		io.WriteString(stderr, r.stderr)
		return r.code, nil
	}
}

type result = struct {
	stderr string
	code   int
}

func TestConnect_RetriesTimeoutsThenGivesUp(t *testing.T) {
	var out, errOut bytes.Buffer
	calls := 0
	code := Connect(testHost, Options{
		Out: &out, Stderr: &errOut,
		Run: fakeRunner(&calls, result{"ssh: connect to host 10.30.0.36 port 22: Connection timed out\r\n", 255}),
	})

	if code != 255 {
		t.Errorf("exit code = %d, want 255", code)
	}
	if calls != DefaultAttempts {
		t.Errorf("ssh ran %d times, want %d", calls, DefaultAttempts)
	}
	got := out.String()
	for _, want := range []string{
		"Connecting to vuepay-gw (vueadmin@10.30.0.36)...\n",
		"(retrying 2/5)", "(retrying 5/5)",
		"connection timed out after 5 attempts",
		"OpenVPN Vuepay",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
	if errOut.Len() != 0 {
		t.Errorf("timeout line should be hidden from stderr, got %q", errOut.String())
	}
}

func TestConnect_SucceedsOnRetry(t *testing.T) {
	var out, errOut bytes.Buffer
	calls := 0
	code := Connect(testHost, Options{
		Out: &out, Stderr: &errOut,
		Run: fakeRunner(&calls,
			result{"ssh: connect to host 10.30.0.36 port 22: Connection timed out\n", 255},
			result{"", 0},
		),
	})
	if code != 0 || calls != 2 {
		t.Fatalf("code=%d calls=%d, want 0 and 2", code, calls)
	}
	if strings.Contains(out.String(), "Could not connect") {
		t.Errorf("unexpected failure message:\n%s", out.String())
	}
}

func TestConnect_AuthFailureIsNotRetried(t *testing.T) {
	var out, errOut bytes.Buffer
	calls := 0
	code := Connect(testHost, Options{
		Out: &out, Stderr: &errOut,
		Run: fakeRunner(&calls, result{"vueadmin@10.30.0.36: Permission denied (publickey).\n", 255}),
	})
	if code != 255 || calls != 1 {
		t.Fatalf("code=%d calls=%d, want 255 and 1", code, calls)
	}
	if !strings.Contains(out.String(), "access denied") {
		t.Errorf("missing auth message:\n%s", out.String())
	}
	if strings.Contains(out.String(), "VPN") {
		t.Errorf("VPN hint should not show for auth errors:\n%s", out.String())
	}
	if !strings.Contains(errOut.String(), "Permission denied") {
		t.Errorf("ssh's own message should pass through, got %q", errOut.String())
	}
}

func TestConnect_DroppedSessionIsNotRetried(t *testing.T) {
	var out, errOut bytes.Buffer
	calls := 0
	code := Connect(testHost, Options{
		Out: &out, Stderr: &errOut,
		Run: fakeRunner(&calls, result{"client_loop: send disconnect: Connection timed out\n", 255}),
	})
	if code != 255 || calls != 1 {
		t.Fatalf("code=%d calls=%d, want 255 and 1", code, calls)
	}
	if strings.Contains(out.String(), "Could not connect") {
		t.Errorf("a session that already started must not be reported as a connect failure:\n%s", out.String())
	}
}

func TestConnect_RemoteExitCodeIsReturned(t *testing.T) {
	var out bytes.Buffer
	calls := 0
	code := Connect(testHost, Options{Out: &out, Stderr: io.Discard, Run: fakeRunner(&calls, result{"", 3})})
	if code != 3 || calls != 1 {
		t.Fatalf("code=%d calls=%d, want 3 and 1", code, calls)
	}
}

func TestStderrFilter_PromptsPassImmediately(t *testing.T) {
	var out bytes.Buffer
	f := newStderrFilter(&out)
	io.WriteString(f, "vueadmin@10.30.0.36's password: ")
	if out.String() != "vueadmin@10.30.0.36's password: " {
		t.Fatalf("prompt without newline was held back: %q", out.String())
	}
	out.Reset()
	f = newStderrFilter(&out)
	io.WriteString(f, "ssh: conn")
	if strings.Contains(out.String(), "ssh: conn") {
		t.Fatalf("possible connect error should be held until the line ends")
	}
}

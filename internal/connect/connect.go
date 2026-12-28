// Package connect runs "ssh <alias>" for the host picked in the menu,
// printing a status line and retrying when the connection times out.
package connect

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/arthurwdev/lab4app-ssh-menu/internal/sshconfig"
)

const (
	// DefaultAttempts is how many times a timed-out connection is tried.
	DefaultAttempts = 5
	// DefaultTimeout is passed to ssh as ConnectTimeout for each attempt.
	DefaultTimeout = 5 * time.Second
)

// sshExitError is the exit code ssh uses for its own errors (as opposed to
// the exit code of the remote session).
const sshExitError = 255

// Runner runs ssh with the given arguments, writing ssh's own stderr to
// stderr, and returns its exit code. A non-nil error means ssh could not be
// started at all.
type Runner func(args []string, stderr io.Writer) (int, error)

// Options controls a connection.
type Options struct {
	Attempts int
	Timeout  time.Duration
	// Out receives the status line and the final error message.
	Out io.Writer
	// Stderr receives ssh's own stderr, minus the connection errors that
	// this package reports itself.
	Stderr io.Writer
	// ANSI allows moving the cursor up to rewrite the status line in place.
	ANSI bool
	// Run runs ssh; ExecRunner is used when nil.
	Run Runner
}

// ExecRunner runs the real ssh binary attached to the current terminal.
func ExecRunner(args []string, stderr io.Writer) (int, error) {
	cmd := exec.Command("ssh", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 1, err
}

// Connect opens an SSH session to h and returns the exit code sshm should
// exit with.
func Connect(h sshconfig.Host, opts Options) int {
	if opts.Attempts <= 0 {
		opts.Attempts = DefaultAttempts
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.Run == nil {
		opts.Run = ExecRunner
	}
	if opts.Out == nil {
		opts.Out = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}

	args := []string{
		"-o", fmt.Sprintf("ConnectTimeout=%d", int(opts.Timeout.Seconds())),
		"-o", "ConnectionAttempts=1",
		h.Alias,
	}
	status := statusLine(h)

	var last failure
	for attempt := 1; attempt <= opts.Attempts; attempt++ {
		line := status
		if attempt > 1 {
			line += fmt.Sprintf(" (retrying %d/%d)", attempt, opts.Attempts)
		}
		if attempt > 1 && opts.ANSI && last.quiet {
			// Move up to the previous status line and replace it.
			fmt.Fprint(opts.Out, "\x1b[1A\r\x1b[2K")
		}
		fmt.Fprintln(opts.Out, line)

		filter := newStderrFilter(opts.Stderr)
		code, err := opts.Run(args, filter)
		filter.flush()
		if err != nil {
			fmt.Fprintf(opts.Out, "Could not run ssh: %v\n", err)
			return 1
		}
		if code != sshExitError {
			return code
		}

		last = classify(filter)
		if last.kind == failNone {
			// ssh failed after the session started (or for a reason this
			// package does not know); its own message was already shown.
			return code
		}
		if last.kind != failTimeout {
			break
		}
	}

	fmt.Fprintln(opts.Out, failureMessage(h, last, opts.Attempts))
	return sshExitError
}

func statusLine(h sshconfig.Host) string {
	target := h.HostName
	if h.User != "" {
		target = h.User + "@" + target
	}
	return fmt.Sprintf("Connecting to %s (%s)...", h.Alias, target)
}

type failKind int

const (
	failNone failKind = iota
	failTimeout
	failResolve
	failRefused
	failUnreachable
	failAuth
	failHostKey
	failClosed
)

type failure struct {
	kind   failKind
	detail string // the ssh message the failure was detected from
	quiet  bool   // true if ssh printed nothing else on stderr
}

// classify looks for an error that happened before a session was
// established. Errors from a session that already started (for example a
// dropped connection after an hour of work) return failNone, so they are
// never retried.
func classify(f *stderrFilter) failure {
	for _, line := range f.lines {
		if kind := classifyLine(strings.ToLower(line)); kind != failNone {
			return failure{kind: kind, detail: line, quiet: !f.passed}
		}
	}
	return failure{}
}

func classifyLine(lower string) failKind {
	switch {
	case strings.HasPrefix(lower, "ssh: connect to host "),
		strings.Contains(lower, "during banner exchange"),
		strings.HasPrefix(lower, "kex_exchange_identification"):
		switch {
		case strings.Contains(lower, "timed out"):
			return failTimeout
		case strings.Contains(lower, "connection refused"):
			return failRefused
		case strings.Contains(lower, "no route to host"),
			strings.Contains(lower, "network is unreachable"):
			return failUnreachable
		default:
			return failClosed
		}
	case strings.HasPrefix(lower, "ssh: could not resolve hostname"):
		return failResolve
	case strings.Contains(lower, "permission denied ("):
		return failAuth
	case strings.HasPrefix(lower, "host key verification failed"):
		return failHostKey
	}
	return failNone
}

func failureMessage(h sshconfig.Host, f failure, attempts int) string {
	var reason string
	switch f.kind {
	case failTimeout:
		reason = fmt.Sprintf("connection timed out after %d attempts", attempts)
	case failResolve:
		reason = fmt.Sprintf("host name %q not found", h.HostName)
	case failRefused:
		reason = "connection refused (is the SSH server running on this port?)"
	case failUnreachable:
		reason = "host is unreachable (check your network)"
	case failAuth:
		reason = "access denied (check the user and the key or password)"
	case failHostKey:
		reason = "host key check failed (the server key is unknown or has changed)"
	case failClosed:
		reason = "the connection was closed before login"
	}

	msg := fmt.Sprintf("Could not connect to %s: %s.", h.Alias, reason)
	if f.detail != "" {
		msg += "\n  ssh: " + strings.TrimPrefix(f.detail, "ssh: ")
	}
	if h.VPN && (f.kind == failTimeout || f.kind == failUnreachable || f.kind == failResolve) {
		if h.VPNName != "" {
			msg += fmt.Sprintf("\n  This host needs a VPN (%s). Check that it is connected.", h.VPNName)
		} else {
			msg += "\n  This host needs a VPN. Check that it is connected."
		}
	}
	return msg
}

// stderrFilter passes ssh's stderr through to the terminal as it arrives,
// except for the "ssh: connect to host ..." and "ssh: Could not resolve
// hostname ..." lines, which Connect reports in its own words. It keeps a
// copy of every line so the failure can be classified.
//
// Only text that starts with "ssh: " is held back until its line ends;
// anything else (for example a password prompt with no newline) is written
// immediately so interactive prompts are never delayed.
type stderrFilter struct {
	mu      sync.Mutex
	out     io.Writer
	pending []byte
	held    bool // pending has not been written to out yet
	lines   []string
	passed  bool // some text was written through to out
}

const sshPrefix = "ssh: "

// maxKeptLines bounds memory if ssh writes a lot to stderr.
const maxKeptLines = 200

func newStderrFilter(out io.Writer) *stderrFilter {
	return &stderrFilter{out: out}
}

func (f *stderrFilter) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, b := range p {
		if len(f.pending) == 0 {
			f.held = true
		}
		f.pending = append(f.pending, b)
		if f.held && !mayBeSuppressed(f.pending) {
			f.write(f.pending)
			f.held = false
		} else if !f.held {
			f.write([]byte{b})
		}
		if b == '\n' {
			f.endLine()
		}
	}
	return len(p), nil
}

// mayBeSuppressed reports whether line (possibly incomplete) could still be
// a line that the filter hides.
func mayBeSuppressed(line []byte) bool {
	n := min(len(line), len(sshPrefix))
	return string(line[:n]) == sshPrefix[:n]
}

func isSuppressed(line string) bool {
	lower := strings.ToLower(line)
	return strings.HasPrefix(lower, "ssh: connect to host ") ||
		strings.HasPrefix(lower, "ssh: could not resolve hostname ")
}

func (f *stderrFilter) endLine() {
	line := strings.TrimRight(string(f.pending), "\r\n")
	if f.held && !isSuppressed(line) {
		f.write(f.pending)
	}
	if strings.TrimSpace(line) != "" && len(f.lines) < maxKeptLines {
		f.lines = append(f.lines, line)
	}
	f.pending = f.pending[:0]
	f.held = false
}

func (f *stderrFilter) write(b []byte) {
	if len(bytes.TrimSpace(b)) > 0 {
		f.passed = true
	}
	_, _ = f.out.Write(b)
}

// flush handles a last line that ssh did not end with a newline.
func (f *stderrFilter) flush() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.pending) > 0 {
		f.endLine()
	}
}

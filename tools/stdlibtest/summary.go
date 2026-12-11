package main

import (
	"bytes"
	"fmt"
	"io"
	"strings"
)

// failureSummary collects the failures in test output, so they can be listed
// after the whole suite has run.
type failureSummary struct {
	failed []packageFailure

	// Output of the current command that does not yet belong to a package.
	line    []byte
	tests   []string
	fatal   string
	pkgSeen bool
}

type packageFailure struct {
	name  string
	tests []string
	fatal string
}

type summaryWriter struct {
	s   *failureSummary
	out io.Writer
}

func (s *failureSummary) writer(out io.Writer) io.Writer {
	return summaryWriter{s, out}
}

func (w summaryWriter) Write(p []byte) (int, error) {
	n, err := w.out.Write(p)
	s := w.s
	for _, c := range p[:n] {
		if c != '\n' {
			s.line = append(s.line, c)
			continue
		}
		s.scanLine(string(bytes.TrimRight(s.line, "\r")))
		s.line = s.line[:0]
	}
	return n, err
}

func (s *failureSummary) scanLine(line string) {
	trimmed := strings.TrimLeft(line, " \t")
	switch {
	case strings.HasPrefix(trimmed, "--- FAIL: "):
		name, _, _ := strings.Cut(strings.TrimPrefix(trimmed, "--- FAIL: "), " ")
		s.tests = append(s.tests, name)
	case strings.HasPrefix(line, "panic: ") || strings.HasPrefix(line, "fatal error: "):
		if s.fatal == "" {
			s.fatal = line
		}
	case strings.HasPrefix(line, "FAIL\t"):
		name, _, _ := strings.Cut(strings.TrimPrefix(line, "FAIL\t"), "\t")
		s.failed = append(s.failed, packageFailure{name, s.tests, s.fatal})
		s.reset()
		s.pkgSeen = true
	case strings.HasPrefix(line, "ok  \t"):
		s.reset()
		s.pkgSeen = true
	}
}

func (s *failureSummary) reset() {
	s.tests = nil
	s.fatal = ""
}

// finish ends the output of one command. A command that failed without
// naming a package, such as a build error, is listed by its packages.
func (s *failureSummary) finish(command []string, err error) {
	if len(s.line) != 0 {
		s.scanLine(string(s.line))
		s.line = s.line[:0]
	}
	if err != nil && (!s.pkgSeen || len(s.tests) != 0 || s.fatal != "") {
		name := strings.Join(packageArgs(command), " ")
		s.failed = append(s.failed, packageFailure{name, s.tests, s.fatal})
	}
	s.reset()
	s.pkgSeen = false
}

func (s *failureSummary) print(w io.Writer) {
	if len(s.failed) == 0 {
		return
	}
	fmt.Fprintln(w, "\nfailed packages:")
	for _, f := range s.failed {
		detail := strings.Join(f.tests, " ")
		if f.fatal != "" {
			detail = strings.TrimSpace(detail + " " + f.fatal)
		}
		if detail == "" {
			fmt.Fprintf(w, "\t%s\n", f.name)
		} else {
			fmt.Fprintf(w, "\t%s: %s\n", f.name, detail)
		}
	}
}

// packageArgs returns the package names at the end of a test command.
func packageArgs(command []string) []string {
	i := len(command)
	for i > 0 && !strings.HasPrefix(command[i-1], "-") {
		i--
	}
	return command[i:]
}

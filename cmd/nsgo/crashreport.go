package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// crashReport is what the tool reads of a macOS crash report (.ips): a line of JSON about the report, then the report as one more JSON value. A simulator's apps are the Mac's processes, whose reports the Mac writes, so theirs have the same form.
type crashReport struct {
	path      string
	PID       int `json:"pid"`
	Exception struct {
		Type    string `json:"type"`
		Signal  string `json:"signal"`
		Subtype string `json:"subtype"`
		Message string `json:"message"`
	} `json:"exception"`
	Termination struct {
		Namespace string   `json:"namespace"`
		Indicator string   `json:"indicator"`
		Reasons   []string `json:"reasons"`
		Details   []string `json:"details"`
	} `json:"termination"`
	// Messages are what the system's libraries said as the process ended, by library, such as the assertion that failed.
	Messages       map[string][]string `json:"asi"`
	FaultingThread int                 `json:"faultingThread"`
	Threads        []crashThread       `json:"threads"`
	// ExceptionFrames are where an Objective-C exception nothing caught was thrown.
	ExceptionFrames []crashFrame `json:"lastExceptionBacktrace"`
	Images          []struct {
		Name string `json:"name"`
	} `json:"usedImages"`
}

type crashThread struct {
	Name      string       `json:"name"`
	Queue     string       `json:"queue"`
	Triggered bool         `json:"triggered"`
	Frames    []crashFrame `json:"frames"`
}

type crashFrame struct {
	Image        int    `json:"imageIndex"`
	Offset       uint64 `json:"imageOffset"`
	Symbol       string `json:"symbol"`
	SymbolOffset uint64 `json:"symbolLocation"`
	File         string `json:"sourceFile"`
	Line         int    `json:"sourceLine"`
}

// parseCrashReport reads a .ips file.
func parseCrashReport(data []byte) (*crashReport, error) {
	_, body, ok := bytes.Cut(data, []byte("\n"))
	if !ok {
		return nil, errors.New("the crash report has no body")
	}
	r := new(crashReport)
	if err := json.Unmarshal(body, r); err != nil {
		return nil, fmt.Errorf("the crash report: %w", err)
	}
	return r, nil
}

// findCrashReport returns the report in dir about process pid written since since, or nil: process IDs come back, and reports stay for weeks. One still being written does not parse yet and is not found.
func findCrashReport(dir string, pid int, since time.Time) *crashReport {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".ips" {
			continue
		}
		// A file system may keep whole seconds.
		if info, err := e.Info(); err != nil || info.ModTime().Before(since.Truncate(time.Second)) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if r, err := parseCrashReport(data); err == nil && r.PID == pid {
			r.path = path
			return r
		}
	}
	return nil
}

// waitCrashReport is findCrashReport, waiting up to wait for the system to write the report, which it does some seconds after the process ended.
func waitCrashReport(ctx context.Context, dir string, pid int, since time.Time, wait time.Duration) *crashReport {
	deadline := time.Now().Add(wait)
	for {
		if r := findCrashReport(dir, pid, since); r != nil || !time.Now().Before(deadline) {
			return r
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// crashReportsDir is where macOS writes the reports of the user's processes, a simulator's apps among them.
func crashReportsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Logs", "DiagnosticReports")
}

// A thread that overflowed its stack has hundreds of frames, of which the innermost show what repeats and the outermost what began it.
const crashFramesInner, crashFramesOuter = 100, 40

// write writes why the process ended and the frames of the thread that ended it.
func (r *crashReport) write(out io.Writer) {
	fmt.Fprintf(out, "the crash report %s:\n", r.path)
	line := func(parts ...string) {
		parts = slices.DeleteFunc(parts, func(s string) bool { return s == "" })
		if len(parts) > 0 {
			fmt.Fprintf(out, "    %s\n", strings.Join(parts, " "))
		}
	}
	signal := r.Exception.Signal
	if signal != "" && r.Exception.Type != "" {
		signal = "(" + signal + ")"
	}
	line(r.Exception.Type, signal, r.Exception.Subtype)
	line(r.Exception.Message)
	line(r.Termination.Namespace, r.Termination.Indicator)
	for _, s := range slices.Concat(r.Termination.Reasons, r.Termination.Details) {
		line(s)
	}
	for _, library := range slices.Sorted(maps.Keys(r.Messages)) {
		for _, s := range r.Messages[library] {
			line(library+":", s)
		}
	}
	if len(r.ExceptionFrames) > 0 {
		line("the exception was thrown at:")
		r.writeFrames(out, r.ExceptionFrames)
	}
	at := slices.IndexFunc(r.Threads, func(t crashThread) bool { return t.Triggered })
	if at < 0 {
		at = r.FaultingThread
	}
	if at < 0 || at >= len(r.Threads) {
		return
	}
	t := r.Threads[at]
	name := t.Name
	if name == "" {
		name = t.Queue
	}
	if name != "" {
		name = " (" + name + ")"
	}
	line(fmt.Sprintf("thread %d%s crashed at:", at, name))
	r.writeFrames(out, t.Frames)
}

func (r *crashReport) writeFrames(out io.Writer, frames []crashFrame) {
	// A function that calls itself shows once.
	type run struct{ at, count int }
	var runs []run
	for i, f := range frames {
		if i > 0 && f == frames[i-1] {
			runs[len(runs)-1].count++
			continue
		}
		runs = append(runs, run{i, 1})
	}
	left := 0
	if len(runs) > crashFramesInner+crashFramesOuter {
		end := runs[len(runs)-crashFramesOuter].at
		left = end - runs[crashFramesInner].at
		runs = slices.Delete(runs, crashFramesInner, len(runs)-crashFramesOuter)
	}
	for i, run := range runs {
		if left > 0 && i == crashFramesInner {
			fmt.Fprintf(out, "        … %d more frames …\n", left)
		}
		f := frames[run.at]
		image := "?"
		if f.Image >= 0 && f.Image < len(r.Images) && r.Images[f.Image].Name != "" {
			image = r.Images[f.Image].Name
		}
		where := fmt.Sprintf("0x%x", f.Offset)
		if f.Symbol != "" {
			where = fmt.Sprintf("%s + %d", f.Symbol, f.SymbolOffset)
		}
		if f.File != "" {
			where += fmt.Sprintf(" (%s:%d)", f.File, f.Line)
		}
		if run.count > 1 {
			where += fmt.Sprintf(" … %d times in a row", run.count)
		}
		fmt.Fprintf(out, "    %3d %s %s\n", run.at, image, where)
	}
}

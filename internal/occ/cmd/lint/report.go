// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

package lint

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"

	"sigs.k8s.io/yaml"

	"github.com/openchoreo/openchoreo/tools/language-server/lint/fixer"
	"github.com/openchoreo/openchoreo/tools/language-server/lint/ruleengine"
	"github.com/openchoreo/openchoreo/tools/language-server/lint/ruleengine/template"
)

// diagnosticJSON is the internal machine-readable form of a single validation
// issue, converted into the report structure before printing.
type diagnosticJSON struct {
	File       string `json:"file"`
	Severity   string `json:"severity"`
	Code       string `json:"code"`
	Line       int    `json:"line"`
	Column     int    `json:"column"`
	Message    string `json:"message"`
	Suggestion *sarifSuggestion
}

// sarifLog is the top-level structured report object.
type sarifLog struct {
	LinterVersion string     `json:"linter_version"`
	SchemaVersion string     `json:"schema_version"`
	Runs          []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
	// Fixes lists the repairs -fix applied, omitted when none were made.
	Fixes []fixReport `json:"fixes,omitempty"`
}

// fixReport is one repair applied by -fix, as printed in the JSON report.
type fixReport struct {
	URI     string `json:"uri"`
	Code    string `json:"code"`
	Message string `json:"message"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
}

// fixReports converts the repairs of one file into report entries.
func fixReports(path string, applied []fixer.Applied) []fixReport {
	if len(applied) == 0 {
		return nil
	}
	out := make([]fixReport, 0, len(applied))
	for _, a := range applied {
		out = append(out, fixReport{
			URI:     path,
			Code:    a.Code,
			Message: a.Message,
			From:    a.From,
			To:      a.To,
			Line:    a.Line,
			Column:  a.Column,
		})
	}
	return out
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name string `json:"name"`
}

type sarifResult struct {
	RuleID     string           `json:"ruleId"`
	Level      string           `json:"level"`
	Message    sarifMessage     `json:"message"`
	Locations  []sarifLocation  `json:"locations"`
	Suggestion *sarifSuggestion `json:"suggestion,omitempty"`
}

type sarifSuggestion struct {
	Message  sarifMessage  `json:"message"`
	Location sarifLocation `json:"location"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           *sarifRegion          `json:"region,omitempty"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn"`
}

func buildSARIF(data []diagnosticJSON, fixes []fixReport, schemaVersion string) sarifLog {
	results := make([]sarifResult, 0, len(data))
	for _, d := range data {
		results = append(results, sarifResult{
			RuleID:     d.Code,
			Level:      sarifLevel(d.Severity),
			Message:    sarifMessage{Text: d.Message},
			Locations:  []sarifLocation{sourceLocation(d.File, d.Line, d.Column)},
			Suggestion: d.Suggestion,
		})
	}
	return sarifLog{
		LinterVersion: linterVersion(),
		SchemaVersion: "openchoreo " + schemaVersion,
		Runs: []sarifRun{{
			Tool:    sarifTool{Driver: sarifDriver{Name: "occ linter"}},
			Results: results,
			Fixes:   fixes,
		}},
	}
}

func sourceLocation(file string, line, column int) sarifLocation {
	location := sarifLocation{PhysicalLocation: sarifPhysicalLocation{ArtifactLocation: sarifArtifactLocation{URI: file}}}
	if line > 0 && column > 0 {
		location.PhysicalLocation.Region = &sarifRegion{StartLine: line, StartColumn: column}
	}
	return location
}

// sarifLevel maps a diagnostic severity to a SARIF result level.
func sarifLevel(sev string) string {
	switch sev {
	case valueError, valueWarning:
		return sev
	case "info", "hint":
		return "note"
	default:
		return "note"
	}
}

func printFixReport(w io.Writer, out fileOutcome, includePath bool) {
	if len(out.fixes) == 0 && len(out.skipped) == 0 {
		return
	}

	if len(out.fixes) > 0 {
		for _, f := range out.fixes {
			var line string
			switch {
			case includePath:
				line = fmt.Sprintf("  %s %s: %s", okMarker(), out.path, f.Message)
			case f.Line > 0:
				line = fmt.Sprintf("  %s %s (%d:%d)", okMarker(), f.Message, f.Line, f.Column)
			default:
				line = fmt.Sprintf("  %s %s", okMarker(), f.Message)
			}
			fmt.Fprintln(w, line)
		}
		fmt.Fprintf(w, "  %s %d issue(s) fixed in %s\n", okMarker(), len(out.fixes), out.path)
	}

	// A candidate that was left alone is reported too, so a typo that is still
	// in the file is never mistaken for a missed repair.
	for _, reason := range out.skipped {
		fmt.Fprintf(w, "  %s skipped %s\n", iconFor(ruleengine.SeverityWarning), reason)
	}
}

func printFileOutcome(w io.Writer, out fileOutcome, includePath bool) {
	if out.problem != nil {
		fmt.Fprintf(w, "File: %s\n", out.path)
		printDiagnostic(w, *out.problem, false)
		fmt.Fprintln(w)
		return
	}
	if includePath && out.errs == 0 && out.warns == 0 && len(out.fixes) == 0 && len(out.results) > 0 {
		return
	}

	fmt.Fprintf(w, "File: %s\n\n", out.path)

	printFixReport(w, out, includePath)

	if len(out.results) == 0 {
		fmt.Fprintf(w, "  %s No documents found in file\n", iconFor(ruleengine.SeverityWarning))
		fmt.Fprintln(w)
	}

	for i, res := range out.results {
		kind := res.Kind
		if kind == "" {
			kind = "unknown"
		}
		fmt.Fprintf(w, "Document %d: %s\n", i, kind)

		if len(res.Diagnostics) == 0 {
			fmt.Fprintf(w, "  %s No issues found\n", okMarker())
		} else {
			for _, d := range res.Diagnostics {
				printDiagnostic(w, ruleDiagnostic(out.path, d), includePath)
			}
		}
		fmt.Fprintln(w)
	}
}

// phaseTiming holds the wall-clock time spent in each phase of a folder run.
// The phases add up to roughly the total run time and let the parallel
// validation slice be compared directly across worker counts.
type phaseTiming struct {
	scan     time.Duration // folder walk + apiVersion gate (reads every file)
	index    time.Duration // cross-file reference map (reads every file again)
	validate time.Duration // parallel.Run analysis pool
	print    time.Duration // ordered result printing
}

// fmtMs renders a duration for the phase breakdown: whole milliseconds for
// phases of 1ms or more (e.g. "80ms", "1.452s") and a µs/duration string for
// anything under a millisecond so fast phases stay visible.
func fmtMs(d time.Duration) string {
	if d < time.Millisecond {
		return d.String()
	}
	return d.Round(time.Millisecond).String()
}

// breakdown formats a machine-friendly one-line summary of the phase timing.
func (p phaseTiming) breakdown() string {
	return fmt.Sprintf("[scan %s | index %s | validate %s | print %s]",
		fmtMs(p.scan), fmtMs(p.index), fmtMs(p.validate), fmtMs(p.print))
}

// ValidationReport contains collected findings and the information needed to
// present them. Its formatters do not read or validate the input again.
type ValidationReport struct {
	target        string
	schemaVersion string
	files         []fileOutcome
	problem       *diagnosticJSON
	preRender     []diagnosticJSON
	postRender    []diagnosticJSON
	folder        *folderReport
	fixHint       string
}

type folderReport struct {
	started       time.Time
	timing        phaseTiming
	workers       int
	resourceNames int
	verbose       bool
}

func newValidationReport(path string) ValidationReport {
	return ValidationReport{target: path, schemaVersion: template.CurrentVersion(), fixHint: "<folder path>"}
}

func failedFile(path, code, message string) fileOutcome {
	return fileOutcome{
		path: path, errs: 1,
		problem: &diagnosticJSON{File: path, Severity: valueError, Code: code, Message: message},
	}
}

func (r *ValidationReport) collectRuntimeFindings(files []string, render bool) {
	r.preRender = runPreRenderValidation(files)
	if render {
		r.postRender = runPostRenderValidation(files)
		r.preRender = distinctRuntimeFindings(r.preRender, r.postRender)
	}
}

type reportTotals struct {
	errors, warnings, failed, rewritten int
}

func (r ValidationReport) totals() reportTotals {
	var totals reportTotals
	if r.problem != nil {
		totals.errors = 1
		return totals
	}
	failed := make(map[string]bool)
	for _, file := range r.files {
		totals.errors += file.errs
		totals.warnings += file.warns
		totals.rewritten += countRewritten(file.wrote)
		if file.errs > 0 {
			failed[file.path] = true
		}
	}
	for _, findings := range [][]diagnosticJSON{r.preRender, r.postRender} {
		for _, finding := range findings {
			switch finding.Severity {
			case valueError:
				totals.errors++
				failed[finding.File] = true
			case valueWarning:
				totals.warnings++
			}
		}
	}
	totals.failed = len(failed)
	return totals
}

func (r ValidationReport) findings() []diagnosticJSON {
	var findings []diagnosticJSON
	if r.problem != nil {
		findings = append(findings, *r.problem)
	}
	for _, file := range r.files {
		if file.problem != nil {
			findings = append(findings, *file.problem)
		}
		findings = append(findings, diagnosticsJSON(file.path, file.results)...)
	}
	findings = append(findings, r.preRender...)
	findings = append(findings, r.postRender...)
	return findings
}

func (r ValidationReport) write(format outputFormat, quiet bool, stdout, stderr io.Writer) error {
	if !quiet && format == outputText {
		return r.WriteText(stdout, stderr)
	}

	hasErrors := r.totals().errors > 0
	if quiet && !hasErrors {
		return nil
	}

	findings := r.findings()
	var fixes []fixReport
	if quiet {
		findings = slices.DeleteFunc(findings, func(finding diagnosticJSON) bool {
			return finding.Severity != valueError
		})
		if format == outputText {
			if r.problem != nil {
				stdout = stderr
			}
			for _, finding := range findings {
				printDiagnostic(stdout, finding, true)
			}
			return ErrFindings
		}
	} else {
		for _, file := range r.files {
			fixes = append(fixes, fixReports(file.path, file.fixes)...)
		}
	}

	data, err := json.MarshalIndent(buildSARIF(findings, fixes, r.schemaVersion), "", "  ")
	if err == nil && format == outputYAML {
		data, err = yaml.JSONToYAML(data)
	}
	if err != nil {
		return fmt.Errorf("encoding %s validation report: %w", format, err)
	}
	if format == outputJSON {
		data = append(data, '\n')
	}
	if _, err = stdout.Write(data); err != nil {
		return fmt.Errorf("writing %s validation report: %w", format, err)
	}
	if hasErrors {
		return ErrFindings
	}
	return nil
}

// WriteText renders the report for terminal users and returns its validation
// status. It is shared by occ lint and the apply preflight.
func (r ValidationReport) WriteText(stdout, stderr io.Writer) error {
	if r.problem != nil {
		printDiagnostic(stderr, *r.problem, true)
		return ErrFindings
	}

	start := time.Now()
	if folder := r.folder; folder != nil {
		if len(r.files) == 0 {
			fmt.Fprintf(stdout, "No OpenChoreo YAML files found in %s\n", r.target)
			return nil
		}
		if folder.verbose {
			fmt.Fprintf(stderr, "indexed %d resource name(s) in %s\n", folder.resourceNames, r.target)
		}
		fmt.Fprintf(stdout, "Validating %d YAML file(s) in %s\n\n", len(r.files), r.target)
	}

	for _, file := range r.files {
		printFileOutcome(stdout, file, r.folder != nil)
	}
	printRuntimeFindings(stdout, "Pre-render validation", r.preRender, r.folder != nil)
	printRuntimeFindings(stdout, "Post-render validation", r.postRender, r.folder != nil)

	totals := r.totals()
	var note string
	if totals.rewritten > 0 {
		note = fmt.Sprintf(" (%d file(s) rewritten)", totals.rewritten)
	}
	if folder := r.folder; folder != nil {
		if totals.errors > 0 {
			fmt.Fprintf(stdout, "Validation failed: %d file(s) with issues, %d error(s), %d warning(s) across %d file(s)%s\n",
				totals.failed, totals.errors, totals.warnings, len(r.files), note)
		} else {
			fmt.Fprintf(stdout, "Validation passed: %d file(s), %d warning(s)%s\n", len(r.files), totals.warnings, note)
		}
		timing := folder.timing
		timing.print = time.Since(start)
		fmt.Fprintf(stderr, "Total validation time: %s (%d workers)\n", time.Since(folder.started).Round(time.Millisecond), folder.workers)
		fmt.Fprintln(stderr, timing.breakdown())
	} else if totals.errors > 0 {
		fmt.Fprintf(stdout, "Validation failed: %d error(s), %d warning(s)%s\n", totals.errors, totals.warnings, note)
		fmt.Fprintf(stdout, "Hint: try 'occ lint -fix %s'\n", r.fixHint)
	} else {
		fmt.Fprintf(stdout, "Validation passed: %d warning(s)%s\n", totals.warnings, note)
	}
	if totals.errors > 0 {
		return ErrFindings
	}
	return nil
}

func printRuntimeFindings(w io.Writer, title string, findings []diagnosticJSON, showHeading bool) {
	if len(findings) == 0 {
		return
	}
	if showHeading {
		fmt.Fprintf(w, "%s:\n\n", title)
	}
	for _, finding := range findings {
		printDiagnostic(w, finding, true)
	}
	if showHeading {
		fmt.Fprintln(w)
	}
}

func printDiagnostic(w io.Writer, d diagnosticJSON, includePath bool) {
	severity := ruleengine.SeverityError
	switch d.Severity {
	case valueWarning:
		severity = ruleengine.SeverityWarning
	case "info":
		severity = ruleengine.SeverityInfo
	case "hint":
		severity = ruleengine.SeverityHint
	}
	fmt.Fprintf(w, "  %s", iconFor(severity))
	if includePath {
		fmt.Fprintf(w, " %s", d.File)
	}
	if d.Line > 0 {
		separator := " "
		if includePath {
			separator = ":"
		}
		fmt.Fprintf(w, "%s%d:%d", separator, d.Line, d.Column)
	}
	if d.Code != "" {
		fmt.Fprintf(w, " [%s]", d.Code)
	}
	fmt.Fprintf(w, " %s\n", d.Message)
	if d.Suggestion != nil {
		fmt.Fprintf(w, "    Hint: %s\n", d.Suggestion.Message.Text)
	}
}

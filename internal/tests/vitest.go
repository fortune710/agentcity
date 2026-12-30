package tests

import (
	"encoding/json"
	"fmt"
)

// ReportParser parses a raw report payload.
type ReportParser interface {
	Parse([]byte) (*Report, error)
}

type parserFunc func([]byte) (*Report, error)

func (f parserFunc) Parse(data []byte) (*Report, error) { return f(data) }

// VitestParser parses Vitest JSON reports.
func VitestParser() ReportParser { return parserFunc(ParseVitestJSON) }

// JestParser parses Jest JSON reports.
func JestParser() ReportParser { return parserFunc(ParseJestJSON) }

// JUnitParser parses JUnit XML reports.
func JUnitParser() ReportParser { return parserFunc(ParseJUnitXML) }

type jsReport struct {
	TestResults []struct {
		Name             string `json:"name"`
		AssertionResults []struct {
			FullName string `json:"fullName"`
			Title    string `json:"title"`
			Status   string `json:"status"`
		} `json:"assertionResults"`
	} `json:"testResults"`
}

// ParseVitestJSON parses a Vitest JSON reporter payload.
func ParseVitestJSON(data []byte) (*Report, error) { return parseJSReport(data, "vitest") }

// ParseJestJSON parses a Jest --json payload.
func ParseJestJSON(data []byte) (*Report, error) { return parseJSReport(data, "jest") }

func parseJSReport(data []byte, source string) (*Report, error) {
	var raw jsReport
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse %s json: %w", source, err)
	}
	out := &Report{Source: source}
	for _, suite := range raw.TestResults {
		for _, a := range suite.AssertionResults {
			name := a.FullName
			if name == "" {
				name = a.Title
			}
			status := CaseSkip
			switch a.Status {
			case "passed", "pass":
				status = CasePass
			case "failed", "fail":
				status = CaseFail
			}
			out.Cases = append(out.Cases, Case{Name: name, File: suite.Name, Status: status})
		}
	}
	return out, nil
}

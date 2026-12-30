package tests

import (
	"encoding/xml"
	"fmt"
	"strings"
)

type junitSuite struct {
	Suites []junitSuite `xml:"testsuite"`
	Cases  []junitCase  `xml:"testcase"`
}

type junitCase struct {
	Name      string  `xml:"name,attr"`
	ClassName string  `xml:"classname,attr"`
	File      string  `xml:"file,attr"`
	Failure   *string `xml:"failure"`
	Error     *string `xml:"error"`
	Skipped   *string `xml:"skipped"`
}

// ParseJUnitXML parses Pytest, gotestsum, and generic JUnit XML.
func ParseJUnitXML(data []byte) (*Report, error) {
	var root junitSuite
	if err := xml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("parse junit xml: %w", err)
	}
	out := &Report{Source: "junit"}
	collectJUnitCases(root, out)
	return out, nil
}

func collectJUnitCases(suite junitSuite, out *Report) {
	for _, c := range suite.Cases {
		status := CasePass
		switch {
		case c.Failure != nil || c.Error != nil:
			status = CaseFail
		case c.Skipped != nil:
			status = CaseSkip
		}
		file := c.File
		if file == "" && strings.Contains(c.ClassName, ".") && !strings.Contains(c.ClassName, "/") {
			file = strings.ReplaceAll(c.ClassName, ".", "/") + ".py"
		}
		out.Cases = append(out.Cases, Case{Name: c.Name, File: file, ClassName: c.ClassName, Status: status})
	}
	for _, child := range suite.Suites {
		collectJUnitCases(child, out)
	}
}

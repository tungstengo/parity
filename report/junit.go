package report

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/tungstengo/parity/runner"
)

// JUnit writes results as JUnit XML, the format CI systems read: one test
// suite per scenario and one test case per step. A step with differences is
// a failure; a step or scenario that could not run is an error.
func JUnit(w io.Writer, results []runner.Result) error {
	root := junitSuites{Name: "parity"}

	for _, res := range results {
		suite := junitSuite{Name: res.Scenario.Name, File: res.Scenario.File}

		if res.Err != nil {
			suite.Cases = append(suite.Cases, junitCase{
				Class: res.Scenario.Name,
				Name:  "setup",
				Error: &junitProblem{Message: "scenario could not run", Text: res.Err.Error()},
			})
		}

		for _, s := range res.Steps {
			c := junitCase{
				Class: res.Scenario.Name,
				Name:  stepName(s),
				Time:  seconds(s.Took),
			}
			switch {
			case s.Err != nil:
				c.Error = &junitProblem{Message: "step could not run", Text: s.Err.Error()}
			case len(s.Diffs) > 0:
				c.Failure = &junitProblem{
					Message: fmt.Sprintf("%d difference(s) between old and new", len(s.Diffs)),
					Text:    strings.Join(s.Diffs, "\n"),
				}
			}
			c.Output = strings.Join(s.Notes, "\n")
			suite.Cases = append(suite.Cases, c)
			suite.Time += s.Took.Seconds()
		}

		suite.count()
		root.add(suite)
	}

	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(root); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

func stepName(s runner.StepResult) string {
	return fmt.Sprintf("%d. %s %s", s.Number, s.Method, s.Path)
}

func seconds(d time.Duration) string {
	return fmt.Sprintf("%.3f", d.Seconds())
}

type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Name     string       `xml:"name,attr"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Errors   int          `xml:"errors,attr"`
	Time     string       `xml:"time,attr"`
	Suites   []junitSuite `xml:"testsuite"`

	seconds float64
}

func (s *junitSuites) add(suite junitSuite) {
	s.Suites = append(s.Suites, suite)
	s.Tests += suite.Tests
	s.Failures += suite.Failures
	s.Errors += suite.Errors
	s.seconds += suite.Time
	s.Time = fmt.Sprintf("%.3f", s.seconds)
}

type junitSuite struct {
	Name     string      `xml:"name,attr"`
	File     string      `xml:"file,attr,omitempty"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Errors   int         `xml:"errors,attr"`
	Time     float64     `xml:"-"`
	TimeAttr string      `xml:"time,attr"`
	Cases    []junitCase `xml:"testcase"`
}

func (s *junitSuite) count() {
	s.Tests = len(s.Cases)
	for _, c := range s.Cases {
		if c.Failure != nil {
			s.Failures++
		}
		if c.Error != nil {
			s.Errors++
		}
	}
	s.TimeAttr = fmt.Sprintf("%.3f", s.Time)
}

type junitCase struct {
	Class   string        `xml:"classname,attr"`
	Name    string        `xml:"name,attr"`
	Time    string        `xml:"time,attr,omitempty"`
	Failure *junitProblem `xml:"failure,omitempty"`
	Error   *junitProblem `xml:"error,omitempty"`
	Output  string        `xml:"system-out,omitempty"`
}

type junitProblem struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
}

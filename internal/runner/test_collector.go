package runner

import (
	"strings"
	"time"

	"github.com/rsanheim/plur/internal/types"
)

type TestCollector struct {
	tests             []types.TestCaseNotification
	failureCount      int
	pendingCount      int
	loadTime          time.Duration // from suite_started
	startedTestCount  int           // from suite_started; 0 when the framework doesn't report it
	splitIDs          map[string]types.SplitIDs
	suiteFinished     bool
	suiteCounts       types.SuiteNotification
	rawOutput         strings.Builder
	formattedFailures string
	formattedPending  string
	formattedSummary  string
}

const rawOutputBufferSize = 1024 * 8

func NewTestCollector() *TestCollector {
	tc := &TestCollector{
		tests: make([]types.TestCaseNotification, 0, 100),
	}
	tc.rawOutput.Grow(rawOutputBufferSize)
	return tc
}

func (collector *TestCollector) AddNotification(n types.TestNotification) {
	switch n.GetEvent() {
	case types.TestPassed, types.TestFailed, types.TestPending:
		if tc, ok := n.(types.TestCaseNotification); ok {
			collector.tests = append(collector.tests, tc)
			switch n.GetEvent() {
			case types.TestFailed:
				collector.failureCount++
			case types.TestPending:
				collector.pendingCount++
			default:
			}
		}
	case types.SuiteStarted:
		if suite, ok := n.(types.SuiteNotification); ok {
			collector.loadTime = suite.LoadTime
			collector.startedTestCount = suite.TestCount
			collector.splitIDs = suite.SplitIDs
		}
	case types.SuiteFinished:
		if suite, ok := n.(types.SuiteNotification); ok {
			collector.suiteFinished = true
			collector.suiteCounts = suite
		}
	case types.RawOutput, types.TestStdout:
		switch v := n.(type) {
		case types.FormattedFailuresNotification:
			collector.formattedFailures = v.Content
		case types.FormattedPendingNotification:
			collector.formattedPending = v.Content
		case types.FormattedSummaryNotification:
			collector.formattedSummary = v.Content
		case types.OutputNotification:
			collector.rawOutput.WriteString(v.Content + "\n")
		}
	}
}

func (collector *TestCollector) BuildResult() WorkerResult {
	result := WorkerResult{
		Output:            collector.rawOutput.String(),
		FileLoadTime:      collector.loadTime,
		ExampleCount:      len(collector.tests),
		AssertionCount:    0,
		FailureCount:      collector.failureCount,
		ErrorCount:        0,
		PendingCount:      collector.pendingCount,
		Tests:             collector.tests,
		SplitIDs:          collector.splitIDs,
		FormattedFailures: collector.formattedFailures,
		FormattedPending:  collector.formattedPending,
		FormattedSummary:  collector.formattedSummary,
	}

	// Trust suite_finished even for zeros. Minitest reports errors as
	// TestFailed events but counts them separately in the summary.
	if collector.suiteFinished {
		result.ExampleCount = collector.suiteCounts.TestCount
		result.AssertionCount = collector.suiteCounts.AssertionCount
		result.FailureCount = collector.suiteCounts.FailureCount
		result.ErrorCount = collector.suiteCounts.ErrorCount
		result.PendingCount = collector.suiteCounts.PendingCount
		result.Incomplete = collector.startedTestCount > 0 && collector.suiteCounts.TestCount < collector.startedTestCount
	}

	return result
}

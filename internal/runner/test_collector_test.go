package runner

import (
	"testing"
	"time"

	"github.com/rsanheim/plur/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTestCollector_AddNotification(t *testing.T) {
	collector := NewTestCollector()

	passedTest := types.TestCaseNotification{
		Event:           types.TestPassed,
		TestID:          "test-1",
		Description:     "should pass",
		FullDescription: "Test should pass",
		Location:        "spec/example_spec.rb:10",
		FilePath:        "spec/example_spec.rb",
		LineNumber:      10,
		Duration:        100 * time.Millisecond,
	}
	collector.AddNotification(passedTest)

	failedTest := types.TestCaseNotification{
		Event:           types.TestFailed,
		TestID:          "test-2",
		Description:     "should fail",
		FullDescription: "Test should fail",
		Location:        "spec/example_spec.rb:20",
		FilePath:        "spec/example_spec.rb",
		LineNumber:      20,
		Duration:        50 * time.Millisecond,
	}
	collector.AddNotification(failedTest)

	pendingTest := types.TestCaseNotification{
		Event:           types.TestPending,
		TestID:          "test-3",
		Description:     "should be pending",
		FullDescription: "Test should be pending",
		Location:        "spec/example_spec.rb:30",
		FilePath:        "spec/example_spec.rb",
		LineNumber:      30,
		PendingMessage:  "Not yet implemented",
	}
	collector.AddNotification(pendingTest)

	suiteFinished := types.SuiteNotification{
		Event:        types.SuiteFinished,
		TestCount:    3,
		FailureCount: 1,
		PendingCount: 1,
		LoadTime:     200 * time.Millisecond,
		Duration:     1 * time.Second,
	}
	collector.AddNotification(suiteFinished)

	rawOutput := types.OutputNotification{
		Event:   types.RawOutput,
		Content: "Some test output",
	}
	collector.AddNotification(rawOutput)

	assert.Len(t, collector.tests, 3)
	assert.Equal(t, 1, collector.failureCount)
	assert.Equal(t, 1, collector.pendingCount)
	assert.True(t, collector.suiteFinished)
	assert.Equal(t, "Some test output\n", collector.rawOutput.String())
}

func TestTestCollector_BuildResult(t *testing.T) {
	collector := NewTestCollector()

	collector.AddNotification(types.TestCaseNotification{
		Event:           types.TestPassed,
		TestID:          "test-1",
		FullDescription: "Example passes",
		LineNumber:      10,
	})

	collector.AddNotification(types.TestCaseNotification{
		Event:           types.TestFailed,
		TestID:          "test-2",
		FullDescription: "Example fails",
		LineNumber:      20,
	})

	collector.AddNotification(types.SuiteNotification{
		Event:    types.SuiteStarted,
		LoadTime: 100 * time.Millisecond,
	})
	collector.AddNotification(types.SuiteNotification{
		Event:          types.SuiteFinished,
		TestCount:      2,
		AssertionCount: 5,
		FailureCount:   1,
		ErrorCount:     0,
		PendingCount:   0,
	})

	collector.AddNotification(types.OutputNotification{
		Event:   types.RawOutput,
		Content: "Test output line 1",
	})
	collector.AddNotification(types.OutputNotification{
		Event:   types.RawOutput,
		Content: "Test output line 2",
	})

	result := collector.BuildResult()

	assert.Equal(t, 2, result.ExampleCount)
	assert.Equal(t, 5, result.AssertionCount)
	assert.Equal(t, 1, result.FailureCount)
	assert.Equal(t, 0, result.ErrorCount)
	assert.Equal(t, 100*time.Millisecond, result.FileLoadTime)
	assert.Equal(t, "Test output line 1\nTest output line 2\n", result.Output)

	var failures []types.TestCaseNotification
	for _, test := range result.Tests {
		if test.Event == types.TestFailed {
			failures = append(failures, test)
		}
	}
	require.Len(t, failures, 1)
	failure := failures[0]
	assert.Equal(t, "Example fails", failure.FullDescription)
	assert.Equal(t, 20, failure.LineNumber)
}

func TestTestCollector_BuildResult_Success(t *testing.T) {
	collector := NewTestCollector()

	collector.AddNotification(types.TestCaseNotification{
		Event:  types.TestPassed,
		TestID: "test-1",
	})
	collector.AddNotification(types.TestCaseNotification{
		Event:  types.TestPassed,
		TestID: "test-2",
	})

	result := collector.BuildResult()

	assert.Equal(t, 2, result.ExampleCount)
	assert.Equal(t, 0, result.FailureCount)

	var failureCount int
	for _, test := range result.Tests {
		if test.Event == types.TestFailed {
			failureCount++
		}
	}
	assert.Equal(t, 0, failureCount)
}

func TestTestCollector_SuiteStartedPreservesLoadTime(t *testing.T) {
	collector := NewTestCollector()

	collector.AddNotification(types.SuiteNotification{
		Event:     types.SuiteStarted,
		TestCount: 5,
		LoadTime:  1500 * time.Millisecond,
	})

	collector.AddNotification(types.TestCaseNotification{
		Event:  types.TestPassed,
		TestID: "test-1",
	})
	collector.AddNotification(types.TestCaseNotification{
		Event:  types.TestPassed,
		TestID: "test-2",
	})

	collector.AddNotification(types.SuiteNotification{
		Event:        types.SuiteFinished,
		TestCount:    2,
		FailureCount: 0,
		PendingCount: 0,
		Duration:     2 * time.Second,
	})

	result := collector.BuildResult()

	assert.Equal(t, 1500*time.Millisecond, result.FileLoadTime, "LoadTime from SuiteStarted should be preserved")
	assert.Equal(t, 2, result.ExampleCount)
}

// A worker can exit before sending suite_finished.
func TestTestCollector_BuildResult_SuiteStartedWithoutFinished(t *testing.T) {
	collector := NewTestCollector()

	collector.AddNotification(types.SuiteNotification{
		Event:    types.SuiteStarted,
		LoadTime: 50 * time.Millisecond,
	})

	collector.AddNotification(types.TestCaseNotification{
		Event:  types.TestPassed,
		TestID: "PassingTest#test_one",
	})
	collector.AddNotification(types.TestCaseNotification{
		Event:  types.TestFailed,
		TestID: "FailingTest#test_two",
	})

	result := collector.BuildResult()

	assert.Equal(t, 2, result.ExampleCount, "should count from test_result rows, not suite_started zeros")
	assert.Equal(t, 1, result.FailureCount, "should count from test_result rows, not suite_started zeros")
	assert.Equal(t, 50*time.Millisecond, result.FileLoadTime, "LoadTime from suite_started should be preserved")
}

// Minitest sends errors as TestFailed events, so the final zero prevents double counting.
func TestTestCollector_BuildResult_SuiteFinishedZerosAreAuthoritative(t *testing.T) {
	collector := NewTestCollector()

	collector.AddNotification(types.TestCaseNotification{
		Event:  types.TestFailed,
		TestID: "ErrorsOnlyTest#test_raises",
		Status: "error",
	})
	collector.AddNotification(types.TestCaseNotification{
		Event:  types.TestFailed,
		TestID: "ErrorsOnlyTest#test_also_raises",
		Status: "error",
	})
	collector.AddNotification(types.SuiteNotification{
		Event:      types.SuiteFinished,
		TestCount:  2,
		ErrorCount: 2,
	})

	result := collector.BuildResult()

	assert.Equal(t, 2, result.ExampleCount)
	assert.Equal(t, 0, result.AssertionCount)
	assert.Equal(t, 0, result.FailureCount)
	assert.Equal(t, 2, result.ErrorCount)
}

func TestTestCollector_SuiteStartedAndFinishedBothHaveLoadTime(t *testing.T) {
	collector := NewTestCollector()

	collector.AddNotification(types.SuiteNotification{
		Event:     types.SuiteStarted,
		TestCount: 3,
		LoadTime:  800 * time.Millisecond,
	})

	collector.AddNotification(types.SuiteNotification{
		Event:        types.SuiteFinished,
		TestCount:    3,
		FailureCount: 0,
		LoadTime:     500 * time.Millisecond,
	})

	result := collector.BuildResult()

	assert.Equal(t, 800*time.Millisecond, result.FileLoadTime, "LoadTime from SuiteStarted should take precedence")
}

func TestTestCollector_BuildResult_Incomplete(t *testing.T) {
	for _, tt := range []struct {
		name       string
		started    int
		finished   int
		incomplete bool
	}{
		{"all started tests finished", 4, 4, false},
		{"fewer tests finished than started", 4, 2, true},
		{"framework does not report a started count", 0, 2, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			collector := NewTestCollector()
			collector.AddNotification(types.SuiteNotification{Event: types.SuiteStarted, TestCount: tt.started})
			collector.AddNotification(types.SuiteNotification{Event: types.SuiteFinished, TestCount: tt.finished})

			assert.Equal(t, tt.incomplete, collector.BuildResult().Incomplete)
		})
	}
}

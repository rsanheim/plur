package runner

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rsanheim/plur/internal/framework"
	"github.com/rsanheim/plur/internal/types"
)

// WorkerErrorExitCode is used for abnormal worker termination.
const WorkerErrorExitCode = 70

type WorkerResult struct {
	ExitCode       int // Framework exit code, or WorkerErrorExitCode for abnormal termination
	AbnormalExit   bool
	Incomplete     bool // Worker finished without running every test it started with
	Output         string
	Error          error
	FileLoadTime   time.Duration
	ExampleCount   int
	AssertionCount int
	FailureCount   int
	ErrorCount     int
	PendingCount   int
	Tests          []types.TestCaseNotification
	SplitIDs       map[string]types.SplitIDs // ids loaded per split file, from RSpec's start

	// Formatted output from RSpec
	FormattedFailures string
	FormattedPending  string
	FormattedSummary  string
}

type OutputMessage struct {
	Type    string
	Content string
}

type TestSummary struct {
	TotalExamples     int
	TotalAssertions   int
	TotalFailures     int
	TotalErrors       int
	WallTime          time.Duration
	TotalFileLoadTime time.Duration  // Workers load in parallel, so use the maximum.
	ExitCode          int            // Worker exit code; errors outside examples take precedence over failures
	ErroredFiles      []WorkerResult // Workers that had errors running tests
	TotalPending      int            // Total pending/skipped tests

	// Formatted output from RSpec
	FormattedFailures      string
	FormattedPending       string
	FormattedSummary       string
	FormattedRerunCommands string
	FailuresWithoutReruns  []types.TestCaseNotification
}

// selectExitCode gives abnormal exits priority, then errors outside examples,
// then other nonzero exits. Ties retain worker assignment order.
func selectExitCode(results []WorkerResult) int {
	code := 0
	exitCodeFromError := false
	for _, result := range results {
		if result.AbnormalExit {
			return WorkerErrorExitCode
		}
		if result.ExitCode == 0 {
			continue
		}
		isError := result.ErrorCount > 0 || result.ExampleCount == 0
		if code == 0 || (isError && !exitCodeFromError) {
			code = result.ExitCode
			exitCodeFromError = isError
		}
	}
	return code
}

func BuildTestSummary(results []WorkerResult, wallTime time.Duration) TestSummary {
	summary := TestSummary{
		WallTime:     wallTime,
		ErroredFiles: []WorkerResult{},
	}

	singleWorkerMode := len(results) == 1
	summary.ExitCode = selectExitCode(results)

	for _, result := range results {
		summary.TotalExamples += result.ExampleCount
		summary.TotalAssertions += result.AssertionCount
		summary.TotalFailures += result.FailureCount
		summary.TotalErrors += result.ErrorCount
		summary.TotalPending += result.PendingCount

		if result.FileLoadTime > summary.TotalFileLoadTime {
			summary.TotalFileLoadTime = result.FileLoadTime
		}

		_, rerunCommands, _ := strings.Cut(result.FormattedSummary, "\nFailed examples:\n\n")
		if rerunCommands != "" {
			summary.FormattedRerunCommands += strings.TrimSuffix(rerunCommands, "\n") + "\n"
		} else {
			for _, test := range result.Tests {
				if test.Event == types.TestFailed {
					summary.FailuresWithoutReruns = append(summary.FailuresWithoutReruns, test)
				}
			}
		}
		if result.AbnormalExit || (result.ExitCode != 0 && result.ExampleCount == 0) {
			summary.ErroredFiles = append(summary.ErroredFiles, result)
		}

		if result.FormattedFailures != "" {
			summary.FormattedFailures += result.FormattedFailures
		}
		if result.FormattedPending != "" {
			summary.FormattedPending += result.FormattedPending
		}
		// Each worker formats only its own totals.
		if singleWorkerMode && result.FormattedSummary != "" {
			summary.FormattedSummary = result.FormattedSummary
		}
	}

	return summary
}

const placeholder string = "‽"

// renumberSummaryOutput replaces the ‽ placeholders emitted by the Ruby
// formatter with real, sequential failure numbers. Each worker emits ‽ because
// it cannot know the global failure count, so plur assigns the final numbers
// here after aggregating output from every worker.
//
// Two marker shapes appear in RSpec output:
//
//	top-level:            "‽)"    -> next incrementing number, e.g. "3)"
//	aggregate sub-failure: "‽.1)" -> the parent failure's number, e.g. "3.1)"
//
// RSpec derives aggregate sub-indices from the number we pass to
// fully_formatted, so both shapes share the same ‽ placeholder; the sub-markers
// must inherit their parent's number rather than consume a new one.
func renumberSummaryOutput(output string) string {
	var b strings.Builder
	b.Grow(len(output))

	count := 0 // most recently assigned top-level failure number
	for i := 0; i < len(output); {
		rest, isMarker := strings.CutPrefix(output[i:], placeholder)
		if !isMarker {
			b.WriteByte(output[i])
			i++
			continue
		}

		switch {
		case strings.HasPrefix(rest, ")"):
			// top-level marker "‽)"
			count++
			b.WriteString(strconv.Itoa(count))
		case count > 0 && len(rest) >= 2 && rest[0] == '.' && rest[1] >= '0' && rest[1] <= '9':
			// aggregate sub-marker "‽.N)" inherits the parent's number
			b.WriteString(strconv.Itoa(count))
		default:
			// stray placeholder that is not a marker; leave it untouched
			b.WriteString(placeholder)
		}
		i += len(placeholder)
	}
	return b.String()
}

func PrintResults(summary TestSummary, colorOutput bool, currentJob framework.Job) {
	parser := currentJob.Framework.Parser()

	// Print pending section first (RSpec outputs pending before failures)
	if summary.FormattedPending != "" {
		fmt.Print("\nPending: (Failures listed here are expected and do not affect your suite's status)\n")
		fmt.Print(renumberSummaryOutput(summary.FormattedPending))
	}

	if summary.FormattedFailures != "" {
		fmt.Print("\nFailures:\n")
		fmt.Print(renumberSummaryOutput(summary.FormattedFailures))
	}

	summaryText := summary.FormattedSummary
	hasFormattedSummary := summaryText != ""
	if !hasFormattedSummary {
		suite := &types.SuiteNotification{
			TestCount:      summary.TotalExamples,
			AssertionCount: summary.TotalAssertions,
			FailureCount:   summary.TotalFailures,
			ErrorCount:     summary.TotalErrors,
			PendingCount:   summary.TotalPending,
		}
		summaryText = parser.FormatSummary(suite, summary.TotalExamples,
			summary.TotalFailures, summary.TotalPending,
			summary.WallTime.Seconds(), summary.TotalFileLoadTime.Seconds())
	}

	if colorOutput && !hasFormattedSummary {
		summaryText = parser.ColorizeSummary(summaryText, summary.ExitCode != 0)
	}
	fmt.Print(summaryText)
	fmt.Println()

	// RSpec already includes failed examples in its formatted summary.
	if !hasFormattedSummary {
		failedList := summary.FormattedRerunCommands + parser.FormatFailuresList(summary.FailuresWithoutReruns)
		if failedList != "" {
			fmt.Println("\nFailed examples:")
			fmt.Print(failedList)
		}
	}

	for _, result := range summary.ErroredFiles {
		if result.Output != "" {
			fmt.Print(result.Output)
		}
		if result.Error == nil {
			continue
		}
		if _, isExit := processExitCode(result.Error); result.AbnormalExit || !isExit {
			fmt.Fprintf(os.Stderr, "Error: %v\n", result.Error)
		}
	}
}

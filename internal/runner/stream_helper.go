package runner

import (
	"bufio"
	"io"
	"strings"
	"sync"

	"github.com/rsanheim/plur/internal/logger"
	"github.com/rsanheim/plur/internal/types"
)

// ReadString keeps draining the pipe even when a line exceeds ScannerBufferSize.
const ScannerBufferSize = 256 * 1024

const (
	colorGreen  = "\033[32m"
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
	colorReset  = "\033[0m"
)

// Pre-compiled output strings to avoid repeated concatenation
var (
	greenDot   = []byte(colorGreen + "." + colorReset)
	redF       = []byte(colorRed + "F" + colorReset)
	redE       = []byte(colorRed + "E" + colorReset)
	yellowStar = []byte(colorYellow + "*" + colorReset)
	plainDot   = []byte(".")
	plainF     = []byte("F")
	plainE     = []byte("E")
	plainStar  = []byte("*")
)

func streamTestOutput(
	stdout, stderr io.Reader,
	parser types.TestOutputParser,
	collector *TestCollector,
	outputChan chan<- OutputMessage,
	workerIndex int,
) {
	var wg sync.WaitGroup

	wg.Go(func() {
		reader := bufio.NewReaderSize(stdout, ScannerBufferSize)

		for {
			line, err := reader.ReadString('\n')
			if err != nil && err != io.EOF {
				logger.Logger.Error("error reading stdout", "error", err, "worker", workerIndex)
				break
			}

			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")

			if err == io.EOF {
				if line == "" {
					break
				}
			}

			notifications, consumed := parser.ParseLine(line)

			for _, notification := range notifications {
				progressType, isProgress := parser.NotificationToProgress(notification)
				if isProgress {
					msg := OutputMessage{Type: progressType}
					if test, ok := notification.(types.TestCaseNotification); ok && test.Event == types.TestFailed {
						msg.Content = test.FailureLine
					}
					outputChan <- msg
				}

				collector.AddNotification(notification)

				// Test output the parser split off a consumed line (e.g. a
				// partial write glued to a structured row) still streams live
				if notification.GetEvent() == types.TestStdout {
					if out, ok := notification.(types.OutputNotification); ok {
						outputChan <- OutputMessage{
							Type:    "stdout",
							Content: out.Content,
						}
					}
				}
			}

			// Collecting streamed output would print it again on worker errors.
			if !consumed {
				outputChan <- OutputMessage{
					Type:    "stdout",
					Content: line,
				}
			}

			if err == io.EOF {
				break
			}
		}
	})

	wg.Go(func() {
		reader := bufio.NewReaderSize(stderr, ScannerBufferSize)

		for {
			line, err := reader.ReadString('\n')
			if err != nil && err != io.EOF {
				logger.Logger.Error("error reading stderr", "error", err, "worker", workerIndex)
				break
			}

			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")

			if err == io.EOF {
				if line == "" {
					break
				}
			}

			outputChan <- OutputMessage{
				Type:    "stderr",
				Content: line,
			}

			if err == io.EOF {
				break
			}
		}
	})

	wg.Wait()
}

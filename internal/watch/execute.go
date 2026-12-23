package watch

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/rsanheim/plur/internal/framework"
	"github.com/rsanheim/plur/internal/logger"
)

// Execution and display share this path so Plur prints exactly what it runs.
// Job.Env wins over inherited variables. Job.Cmd must be non-empty.
func (r JobRun) Command(cwd string) *exec.Cmd {
	argv := slices.Clone(r.Job.Cmd)
	if r.Job.Framework.TargetMode == framework.TargetModeRubyRequire && r.Targets.Len() > 0 {
		// Pass paths as arguments and consume them before Minitest parses ARGV.
		argv = append(argv, "-e", `ARGV.shift(ARGV.length).each { |file| require File.expand_path(file) }`, "--")
	}
	argv = append(argv, r.Targets.Values()...)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), r.Job.Env...)
	return cmd
}

// Inherited environment variables are intentionally omitted from display.
func CommandString(cmd *exec.Cmd, addedEnv []string) string {
	parts := append(slices.Clone(addedEnv), cmd.Args...)
	return strings.Join(parts, " ")
}

// Only the waiting goroutine reaps the child.
type runningJob struct {
	cmd     *exec.Cmd
	run     JobRun
	started time.Time
}

func startJob(run JobRun, cwd string) (*runningJob, error) {
	cmd := run.Command(cwd)
	fmt.Printf("\n[plur] %s\n", CommandString(cmd, run.Job.Env))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return nil, err
	}
	logger.Logger.Info("Executing job", "job", run.Job.Name, "targets", fmt.Sprintf("%+v", run.Targets.Values()))
	return &runningJob{cmd: cmd, run: run, started: time.Now()}, nil
}

func (j *runningJob) wait() error {
	err := j.cmd.Wait()
	logger.Logger.Info("Finished job", "job", j.run.Job.Name, "targets", fmt.Sprintf("%+v", j.run.Targets.Values()), "duration", time.Since(j.started).Round(time.Millisecond))
	return err
}

func (j *runningJob) interrupt() error {
	return j.cmd.Process.Signal(os.Interrupt)
}

func (j *runningJob) kill() error {
	return j.cmd.Process.Kill()
}

package main

import (
	"fmt"
	"strings"

	"github.com/rsanheim/plur/internal/logger"
	"github.com/rsanheim/plur/internal/runner"
	"github.com/rsanheim/plur/internal/watch"
)

func (p *PlurCLI) watchFind(args []string) error {
	planner, err := p.buildWatchPlanner()
	if err != nil {
		return err
	}

	if len(planner.Watches) == 0 {
		fmt.Println("No watch mappings configured.")
		fmt.Println("Either add job/watch configuration to .plur.toml or ensure your project has test files")
		fmt.Println("plur can detect (spec/**/*_spec.rb, test/**/*_test.rb, or **/*_test.go).")
		return nil
	}

	out := logger.StdoutLogger

	path, admitted := planner.Admit(args[0])
	out.Info("checking watch", "file", path)
	if !admitted {
		out.Info("ignored", "file", path)
		return runner.ExitCode{Code: 2}
	}

	plan := planner.Plan(watch.NewTargetSet(path))

	if len(plan.Matches) == 0 {
		out.Info("found rules", "count", 0)
		return runner.ExitCode{Code: 2}
	}

	for _, m := range plan.Matches {
		name := m.Rule.Name
		if name == "" {
			name = "(unnamed)"
		}
		targetTemplate := "[source file]"
		if m.Rule.NoTargets {
			targetTemplate = "[no targets]"
		} else if len(m.Rule.Targets) > 0 {
			targetTemplate = m.Rule.Targets[0]
		}
		out.Info("found rules",
			"name", name,
			"source", m.Rule.Source,
			"jobs", m.Rule.Jobs,
			"target", targetTemplate)
	}

	found := watch.TargetSet{}
	for _, run := range plan.Runs {
		found = found.Union(run.Targets)
	}
	if found.Len() > 0 {
		out.Info("found files", "files", strings.Join(found.Values(), ", "))
	}

	for _, run := range plan.Runs {
		out.Info("would run",
			"job", run.Job.Name,
			"cmd", watch.CommandString(run.Command(planner.CWD), run.Job.Env))
	}

	warned := make(map[string]bool)
	for _, m := range plan.Matches {
		for target := range m.Missing.All() {
			if warned[target] {
				continue
			}
			warned[target] = true
			out.Warn("not found", "file", target)
		}
	}

	if len(plan.Runs) == 0 {
		return runner.ExitCode{Code: 2}
	}

	return nil
}

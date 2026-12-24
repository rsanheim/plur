package main

import (
	"fmt"
	"slices"

	"github.com/rsanheim/plur/internal/runner"
	"github.com/xo/ox"
)

func (p *PlurCLI) runPerWorkerJob(jobName string, args []string) error {
	j, ok := p.runtimeConfig.Jobs[jobName]
	if !ok {
		return fmt.Errorf("job %q not found", jobName)
	}

	run, err := runner.NewRunner(p.globalConfig, nil, j, nil)
	if err != nil {
		return err
	}
	return run.RunArgsPerWorker(slices.Concat(args, p.passthroughArgs))
}

func (p *PlurCLI) workerCommand(name string) ox.Option {
	return ox.Sub(
		ox.Usage(name, "Run a "+name+" command once per worker"), ox.Section(1),
		ox.From(&p.RunFlags), ox.Spec("[tasks...] [flags] [-- args...]"),
		ox.Banner("Run "+name+" once per worker with PARALLEL_TEST_GROUPS and TEST_ENV_NUMBER set.\nUse -- to pass flags through unchanged."),
		ox.Example("  plur "+name+" db:migrate -n 4 -- --trace"),
		ox.Exec(func(args []string) error { return p.runPerWorkerJob(name, args) }),
	)
}

package main

import (
	"fmt"
	"slices"

	"github.com/rsanheim/plur/internal/runner"
)

func runPerWorkerJob(a *app, jobName string, args []string) error {
	j, ok := a.runtimeConfig.Jobs[jobName]
	if !ok {
		return fmt.Errorf("job %q not found", jobName)
	}

	run, err := runner.NewRunner(a.globalConfig, nil, j, nil)
	if err != nil {
		return err
	}
	return run.RunArgsPerWorker(slices.Concat(args, a.Passthrough))
}

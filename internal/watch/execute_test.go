package watch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rsanheim/plur/internal/framework"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJobRunCommand(t *testing.T) {
	cwd := t.TempDir()
	run := JobRun{
		Job: framework.Job{
			Name: "rspec",
			Cmd:  []string{"bundle", "exec", "rspec"},
			Env:  []string{"RAILS_ENV=test"},
		},
		Targets: NewTargetSet("spec/user_spec.rb", "spec/post_spec.rb", "spec/user_spec.rb"),
	}

	cmd := run.Command(cwd)

	assert.Equal(t, []string{"bundle", "exec", "rspec", "spec/user_spec.rb", "spec/post_spec.rb"}, cmd.Args)
	assert.Equal(t, cwd, cmd.Dir)
	assert.Contains(t, cmd.Env, "RAILS_ENV=test")
	assert.GreaterOrEqual(t, len(cmd.Env), len(os.Environ()), "inherited environment is preserved")
}

func TestJobRunCommand_Bare(t *testing.T) {
	run := JobRun{Job: framework.Job{Name: "build", Cmd: []string{"bin/rake", "install"}}}

	cmd := run.Command(t.TempDir())

	assert.Equal(t, []string{"bin/rake", "install"}, cmd.Args)
}

func TestJobRunCommand_MinitestBatch(t *testing.T) {
	run := JobRun{
		Job: framework.Job{
			Name:      "minitest",
			Cmd:       []string{"bundle", "exec", "ruby", "-Itest"},
			Framework: framework.Framework{TargetMode: framework.TargetModeRubyRequire},
		},
		Targets: NewTargetSet("test/first_test.rb", "test/second test_test.rb"),
	}

	cmd := run.Command(t.TempDir())

	require.Len(t, cmd.Args, 9)
	assert.Equal(t, []string{"bundle", "exec", "ruby", "-Itest", "-e"}, cmd.Args[:5])
	assert.Equal(t, []string{"--", "test/first_test.rb", "test/second test_test.rb"}, cmd.Args[6:])
}

func TestJobRunCommand_JobEnvOverridesInherited(t *testing.T) {
	t.Setenv("PLUR_TEST_VAR", "from-environ")
	run := JobRun{
		Job: framework.Job{
			Name: "rspec",
			Cmd:  []string{"rspec"},
			Env:  []string{"PLUR_TEST_VAR=from-job"},
		},
	}

	cmd := run.Command(t.TempDir())

	env := cmd.Environ()
	assert.Contains(t, env, "PLUR_TEST_VAR=from-job")
	assert.NotContains(t, env, "PLUR_TEST_VAR=from-environ")
}

func TestCommandString(t *testing.T) {
	run := JobRun{
		Job: framework.Job{
			Name: "rspec",
			Cmd:  []string{"bundle", "exec", "rspec"},
			Env:  []string{"RAILS_ENV=test"},
		},
		Targets: NewTargetSet("spec/user_spec.rb"),
	}
	cmd := run.Command(t.TempDir())

	assert.Equal(t,
		"RAILS_ENV=test bundle exec rspec spec/user_spec.rb",
		CommandString(cmd, run.Job.Env))
}

func TestCommandString_NoAddedEnv(t *testing.T) {
	run := JobRun{Job: framework.Job{Name: "rspec", Cmd: []string{"rspec"}}}
	cmd := run.Command(t.TempDir())

	assert.Equal(t, "rspec", CommandString(cmd, nil))
}

func TestStartJob_BatchesMultipleTargets(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "args.txt")

	run := JobRun{
		Job: framework.Job{
			Name: "test-batch",
			Cmd:  []string{"sh", "-c", "echo \"$@\" > " + outputFile, "--"},
		},
		Targets: NewTargetSet("file1.rb", "file2.rb", "file3.rb"),
	}

	job, err := startJob(run, tmpDir)
	require.NoError(t, err)
	require.NoError(t, job.wait())

	content, err := os.ReadFile(outputFile)
	require.NoError(t, err)
	output := string(content)
	assert.Contains(t, output, "file1.rb")
	assert.Contains(t, output, "file2.rb")
	assert.Contains(t, output, "file3.rb")
}

func TestStartJob_Bare(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "args.txt")

	run := JobRun{
		Job: framework.Job{
			Name: "test-empty",
			Cmd:  []string{"sh", "-c", "echo ran > args.txt", "--"},
		},
	}

	job, err := startJob(run, tmpDir)
	require.NoError(t, err)
	require.NoError(t, job.wait())

	content, err := os.ReadFile(outputFile)
	require.NoError(t, err)
	assert.Equal(t, "ran\n", string(content))
}

func TestStartJob_JobEnvIsApplied(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "env.txt")

	run := JobRun{
		Job: framework.Job{
			Name: "test-env",
			Cmd:  []string{"sh", "-c", "echo \"$PLUR_TEST_VAR\" > " + outputFile},
			Env:  []string{"PLUR_TEST_VAR=from-job-config"},
		},
	}

	job, err := startJob(run, tmpDir)
	require.NoError(t, err)
	require.NoError(t, job.wait())

	content, err := os.ReadFile(outputFile)
	require.NoError(t, err)
	assert.Equal(t, "from-job-config\n", string(content))
}

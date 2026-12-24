package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xo/ox"
)

func TestConfigLayers(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(project)
	t.Setenv("PLUR_CONFIG_FILE", "extra.toml")
	t.Setenv("PLUR_WORKERS", "5")

	global := filepath.Join(home, ".plur.toml")
	local := filepath.Join(project, ".plur.toml")
	require.NoError(t, os.WriteFile(global, []byte(`
workers = 2
dry-run = true
[job.old]
cmd = ["old"]
[[watch]]
name = "old"
jobs = ["old"]
`), 0600))
	require.NoError(t, os.WriteFile(local, []byte(`
workers = 3
[job.new]
cmd = ["new"]
[spec]
tag = ["a,b", "c"]
`), 0600))
	require.NoError(t, os.WriteFile("extra.toml", []byte(`
workers = 4
[[watch]]
jobs = ["new"]
`), 0600))

	var args struct {
		Workers int      `ox:"workers,env:PLUR_WORKERS"`
		Tags    []string `ox:"tags,name:tag,key:spec-tag"`
		DryRun  bool     `ox:"preview"`
	}
	c, err := ox.NewContext(ox.App(&args), ox.Args("--dry-run=false"))
	require.NoError(t, err)
	cmd, _, err := ox.Parse(c, c.Root, c.Args)
	require.NoError(t, err)
	input, err := LoadConfig(cmd)
	require.NoError(t, err)
	require.NoError(t, c.Fill(cmd))
	assert.Equal(t, []string{global, local, filepath.Join(project, "extra.toml")}, input.ConfigFiles)
	require.Len(t, input.Jobs, 1)
	assert.Equal(t, []string{"new"}, input.Jobs["new"].Cmd)
	require.Len(t, input.WatchMappings, 1)
	assert.Empty(t, input.WatchMappings[0].Name)
	assert.Equal(t, []string{"new"}, input.WatchMappings[0].Jobs)
	assert.Equal(t, []string{"a,b", "c"}, args.Tags)
	assert.Equal(t, 5, args.Workers)
	assert.False(t, args.DryRun)
}

func TestWatchConfigKeys(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	t.Setenv("PLUR_CONFIG_FILE", "")
	for _, config := range []string{"watch-run-timeout = 5", "[watch.run]\ntimeout = 5"} {
		t.Run(config, func(t *testing.T) {
			require.NoError(t, os.WriteFile(".plur.toml", []byte("timeout = 1\n"+config), 0600))
			var args struct {
				Timeout int `ox:"seconds,key:watch-run-timeout"`
			}
			c, err := ox.NewContext(ox.App(&args))
			require.NoError(t, err)
			_, err = LoadConfig(c.Root)
			require.NoError(t, err)
			require.NoError(t, c.Fill(c.Root))
			assert.Equal(t, 5, args.Timeout)
		})
	}
}

package testruntime

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsFullRun(t *testing.T) {
	cases := []struct {
		name            string
		patterns        []string
		tags            []string
		passthroughArgs []string
		want            bool
	}{
		{"default run", nil, nil, nil, true},
		{"with patterns no colon", []string{"spec/foo_spec.rb"}, nil, nil, true},
		{"file:line pattern", []string{"spec/foo_spec.rb:42"}, nil, nil, false},
		{"with tag", nil, []string{"focus"}, nil, false},
		{"with passthrough", nil, nil, []string{"--fail-fast"}, false},
		{"with example id pattern", []string{"spec/foo_spec.rb[1:1]"}, nil, nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsFullRun(tc.patterns, tc.tags, tc.passthroughArgs))
		})
	}
}

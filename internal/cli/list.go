package cli

import (
	"regexp"
	"strings"

	"github.com/xo/ox"
)

// listFlag makes a repeatable flag that takes comma-separated values.
func listFlag(name, usage string, list *[]string, opts ...ox.Option) *ox.Flag {
	g := ox.Flags().Slice(name, usage, append(opts, ox.Split(","))...).Flags[0]
	g.Binds = []ox.Binder{&listVar{list: list}}
	return g
}

// listVar adds the values of a flag to list, without the empty ones. It stands
// in for ox.Split, which takes every backslash as an escape, so that the glob
// `\[id\]` becomes `[id]`, and which keeps empty values.
type listVar struct {
	list  *[]string
	split bool
}

// listValue matches a value up to a comma. A backslash escapes the next character.
var listValue = regexp.MustCompile(`(?s)(?:\\.|[^\\,]|\\$)+`)

func (v *listVar) Bind(s string) error {
	values := []string{s}
	if v.split {
		values = listValue.FindAllString(s, -1)
		for i := range values {
			values[i] = strings.ReplaceAll(values[i], `\,`, ",")
		}
	}
	for _, value := range values {
		if value != "" {
			*v.list = append(*v.list, value)
		}
	}
	return nil
}

func (v *listVar) SetSet(bool) {}

// SetSplit takes nil from ox when the next value is an element of a config
// list, which is not split.
func (v *listVar) SetSplit(split func(string) []string) { v.split = split != nil }

package main

import (
	"reflect"
	"testing"
)

func TestSplitRawArgs_Separator(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		head  []string
		tail  []string
		found bool
	}{
		{
			name: "no_separator_unchanged",
			args: []string{"run", "-f", "Runfile.yml", "test"},
			head: []string{"run", "-f", "Runfile.yml", "test"},
		},
		{
			name:  "separator_splits_head_tail",
			args:  []string{"run", "test", "--", "-run", "TestFoo"},
			head:  []string{"run", "test"},
			tail:  []string{"-run", "TestFoo"},
			found: true,
		},
		{
			name:  "literals_after_separator_in_tail",
			args:  []string{"run", "test", "--", "-x", "--", "KEY=value"},
			head:  []string{"run", "test"},
			tail:  []string{"-x", "--", "KEY=value"},
			found: true,
		},
		{
			name:  "separator_before_task_splits",
			args:  []string{"run", "--", "test"},
			head:  []string{"run"},
			tail:  []string{"test"},
			found: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			head, tail, found := splitRawArgs(tt.args)
			if !reflect.DeepEqual(head, tt.head) {
				t.Fatalf("expected head %q, got %q", tt.head, head)
			}
			if !reflect.DeepEqual(tail, tt.tail) {
				t.Fatalf("expected tail %q, got %q", tt.tail, tail)
			}
			if found != tt.found {
				t.Fatalf("expected found=%v, got %v", tt.found, found)
			}
		})
	}
}

func TestParseInvocationArgs_Arguments(t *testing.T) {
	tests := []struct {
		name string
		raw  []string
		want invocation
		err  bool
	}{
		{
			name: "no_tokens_empty_task",
			raw:  []string{},
			want: invocation{env: map[string]string{}},
		},
		{
			name: "task_only",
			raw:  []string{"deploy"},
			want: invocation{task: "deploy", env: map[string]string{}},
		},
		{
			name: "env_overrides_parsed",
			raw:  []string{"deploy", "A=1", "B=two=three"},
			want: invocation{task: "deploy", env: map[string]string{"A": "1", "B": "two=three"}},
		},
		{
			name: "bare_token_rejected",
			raw:  []string{"deploy", "foo"},
			err:  true,
		},
		{
			name: "separator_without_args",
			raw:  []string{"test", "--"},
			want: invocation{task: "test", env: map[string]string{}},
		},
		{
			name: "separator_forwards_tokens",
			raw:  []string{"test", "--", "-run", "TestFoo"},
			want: invocation{task: "test", env: map[string]string{}, args: []string{"-run", "TestFoo"}},
		},
		{
			name: "second_separator_forwarded",
			raw:  []string{"test", "--", "--"},
			want: invocation{task: "test", env: map[string]string{}, args: []string{"--"}},
		},
		{
			name: "multiple_separators_forwarded",
			raw:  []string{"test", "--", "--", "--verbose"},
			want: invocation{task: "test", env: map[string]string{}, args: []string{"--", "--verbose"}},
		},
		{
			name: "post_separator_not_reinterpreted",
			raw:  []string{"test", "A=1", "--debug", "--", "B=2", "--", "--flag"},
			want: invocation{
				task:  "test",
				env:   map[string]string{"A": "1"},
				args:  []string{"B=2", "--", "--flag"},
				debug: true,
			},
		},
		{
			name: "debug_after_separator_is_arg",
			raw:  []string{"test", "--", "--debug"},
			want: invocation{task: "test", env: map[string]string{}, args: []string{"--debug"}},
		},
		{
			name: "init_after_separator_is_arg",
			raw:  []string{"test", "--", "--init"},
			want: invocation{task: "test", env: map[string]string{}, args: []string{"--init"}},
		},
		{
			name: "empty_arg_preserved",
			raw:  []string{"test", "--", ""},
			want: invocation{task: "test", env: map[string]string{}, args: []string{""}},
		},
		{
			name: "separator_before_task_empty_task",
			raw:  []string{"--", "deploy"},
			want: invocation{env: map[string]string{}, args: []string{"deploy"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseInvocationArgs(tt.raw)

			if tt.err {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("expected %+v, got %+v", tt.want, got)
			}
		})
	}
}

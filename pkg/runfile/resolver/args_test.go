package resolver

import (
	"reflect"
	"testing"
)

func TestCommandArgs_Argv(t *testing.T) {
	tests := []struct {
		name     string
		shell    []string
		cmd      string
		cliArgs  []string
		expected []string
	}{
		{
			name:     "no_cli_args_no_placeholder",
			shell:    []string{"bash", "-c"},
			cmd:      "echo hi",
			expected: []string{"-c", "echo hi"},
		},
		{
			name:     "posix_shell_inserts_placeholder",
			shell:    []string{"bash", "-c"},
			cmd:      `echo "$1"`,
			cliArgs:  []string{"one", "two"},
			expected: []string{"-c", `echo "$1"`, "bash", "one", "two"},
		},
		{
			name:     "absolute_sh_inserts_placeholder",
			shell:    []string{"/bin/sh", "-c"},
			cmd:      "echo hi",
			cliArgs:  []string{"one"},
			expected: []string{"-c", "echo hi", "/bin/sh", "one"},
		},
		{
			name:     "non_posix_appends_args",
			shell:    []string{"python", "-c"},
			cmd:      "import sys; print(sys.argv)",
			cliArgs:  []string{"one", "two"},
			expected: []string{"-c", "import sys; print(sys.argv)", "one", "two"},
		},
		{
			name:     "custom_argv_appends_args",
			shell:    []string{"deno", "eval"},
			cmd:      "console.log('hi')",
			cliArgs:  []string{"one"},
			expected: []string{"eval", "console.log('hi')", "one"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := commandArgs(tt.shell, tt.cmd, tt.cliArgs)
			if !reflect.DeepEqual(got, tt.expected) {
				t.Fatalf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}

func TestSetArgsEnv_Export(t *testing.T) {
	t.Run("no_args_sets_count", func(t *testing.T) {
		env := map[string]string{"EXISTING": "value"}
		setArgsEnv(env, nil)

		expected := map[string]string{"EXISTING": "value", "ARG_COUNT": "0"}
		if !reflect.DeepEqual(env, expected) {
			t.Fatalf("expected %v, got %v", expected, env)
		}
	})

	t.Run("args_exported_one_based", func(t *testing.T) {
		env := map[string]string{}
		setArgsEnv(env, []string{"one", "two words"})

		expected := map[string]string{
			"ARG_COUNT": "2",
			"ARG_1":     "one",
			"ARG_2":     "two words",
		}

		if !reflect.DeepEqual(env, expected) {
			t.Fatalf("expected %v, got %v", expected, env)
		}
	})

	t.Run("stale_args_cleared", func(t *testing.T) {
		env := map[string]string{
			"ARG_COUNT": "2",
			"ARG_1":     "old-one",
			"ARG_2":     "old-two",
			"ARG_NAME":  "not-reserved",
		}
		setArgsEnv(env, []string{"new"})

		expected := map[string]string{
			"ARG_COUNT": "1",
			"ARG_1":     "new",
			"ARG_NAME":  "not-reserved",
		}

		if !reflect.DeepEqual(env, expected) {
			t.Fatalf("expected %v, got %v", expected, env)
		}
	})

	t.Run("clear_removes_stale_args", func(t *testing.T) {
		env := map[string]string{
			"ARG_COUNT": "2",
			"ARG_1":     "old-one",
			"ARG_2":     "old-two",
			"OTHER":     "kept",
		}
		setArgsEnv(env, nil)

		expected := map[string]string{
			"ARG_COUNT": "0",
			"OTHER":     "kept",
		}

		if !reflect.DeepEqual(env, expected) {
			t.Fatalf("expected %v, got %v", expected, env)
		}
	})
}

func TestParseCommands_WithArgs(t *testing.T) {
	t.Run("run_with_args_preserved", func(t *testing.T) {
		cmds, err := parseCommands([]any{
			map[string]any{"run": "child", "withArgs": []any{"one", "two words"}},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(cmds) != 1 {
			t.Fatalf("expected 1 command, got %d", len(cmds))
		}
		if cmds[0].WithArgs == nil {
			t.Fatal("expected WithArgs to be set")
		}
		if !reflect.DeepEqual(*cmds[0].WithArgs, []string{"one", "two words"}) {
			t.Fatalf("unexpected WithArgs: %v", *cmds[0].WithArgs)
		}
	})

	t.Run("empty_with_args_non_nil", func(t *testing.T) {
		cmds, err := parseCommands([]any{
			map[string]any{"run": "child", "withArgs": []any{}},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmds[0].WithArgs == nil {
			t.Fatal("expected WithArgs to be non-nil for an empty list")
		}
		if len(*cmds[0].WithArgs) != 0 {
			t.Fatalf("expected empty WithArgs, got %v", *cmds[0].WithArgs)
		}
	})

	t.Run("absent_with_args_nil", func(t *testing.T) {
		cmds, err := parseCommands([]any{
			map[string]any{"run": "child"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmds[0].WithArgs != nil {
			t.Fatalf("expected nil WithArgs, got %v", *cmds[0].WithArgs)
		}
	})

	t.Run("cmd_with_args_rejected", func(t *testing.T) {
		_, err := parseCommands([]any{
			map[string]any{"cmd": "echo hi", "withArgs": []any{"one"}},
		})
		if err == nil {
			t.Fatal("expected an error, got nil")
		}
	})
}

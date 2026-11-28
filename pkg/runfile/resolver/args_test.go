package resolver

import (
	"reflect"
	"testing"
)

func TestCommandArgs(t *testing.T) {
	tests := []struct {
		name     string
		shell    []string
		cmd      string
		cliArgs  []string
		expected []string
	}{
		{
			name:     "when there are no CLI args, no placeholder must be added",
			shell:    []string{"bash", "-c"},
			cmd:      "echo hi",
			expected: []string{"-c", "echo hi"},
		},
		{
			name:     "when shell is POSIX, a $0 placeholder must be inserted",
			shell:    []string{"bash", "-c"},
			cmd:      `echo "$1"`,
			cliArgs:  []string{"one", "two"},
			expected: []string{"-c", `echo "$1"`, "bash", "one", "two"},
		},
		{
			name:     "when shell is sh by absolute path, a placeholder must be inserted",
			shell:    []string{"/bin/sh", "-c"},
			cmd:      "echo hi",
			cliArgs:  []string{"one"},
			expected: []string{"-c", "echo hi", "/bin/sh", "one"},
		},
		{
			name:     "when shell is not POSIX, args must be appended without a placeholder",
			shell:    []string{"python", "-c"},
			cmd:      "import sys; print(sys.argv)",
			cliArgs:  []string{"one", "two"},
			expected: []string{"-c", "import sys; print(sys.argv)", "one", "two"},
		},
		{
			name:     "when shell is a custom argv list, args must be appended as-is",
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

func TestSetArgsEnv(t *testing.T) {
	t.Run("when there are no args, only the count must be set", func(t *testing.T) {
		env := map[string]string{"EXISTING": "value"}
		setArgsEnv(env, nil)

		expected := map[string]string{"EXISTING": "value", "ARG_COUNT": "0"}
		if !reflect.DeepEqual(env, expected) {
			t.Fatalf("expected %v, got %v", expected, env)
		}
	})

	t.Run("when there are args, they must be exposed 1-based with a count", func(t *testing.T) {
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

	t.Run("stale ARG_N values from a parent must be cleared", func(t *testing.T) {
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

	t.Run("clearing args must remove stale ARG_N values but keep other env", func(t *testing.T) {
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

func TestParseCommandsWithArgs(t *testing.T) {
	t.Run("when run has withArgs, they must be preserved in order", func(t *testing.T) {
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

	t.Run("when withArgs is empty, it must be non-nil to allow clearing", func(t *testing.T) {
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

	t.Run("when withArgs is absent, it must be nil", func(t *testing.T) {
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

	t.Run("when withArgs is used with cmd, it must fail", func(t *testing.T) {
		_, err := parseCommands([]any{
			map[string]any{"cmd": "echo hi", "withArgs": []any{"one"}},
		})
		if err == nil {
			t.Fatal("expected an error, got nil")
		}
	})
}

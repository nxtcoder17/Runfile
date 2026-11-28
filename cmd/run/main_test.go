package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGetRunfilePath_Lookup(t *testing.T) {
	tests := []struct {
		name      string
		files     []string
		wantFile  string
		wantErr   bool
		errSubstr string
	}{
		{
			name:    "no_runfile_returns_not_found",
			wantErr: true,
		},
		{
			name:     "runfile_found",
			files:    []string{"Runfile"},
			wantFile: "Runfile",
		},
		{
			name:     "runfile_yml_found",
			files:    []string{"Runfile.yml"},
			wantFile: "Runfile.yml",
		},
		{
			name:     "runfile_yaml_found",
			files:    []string{"Runfile.yaml"},
			wantFile: "Runfile.yaml",
		},
		{
			name:     "multiple_runfiles_use_runfile",
			files:    []string{"Runfile.yml", "Runfile", "Runfile.yaml"},
			wantFile: "Runfile",
		},
		{
			name:      "runfile_directory_errors",
			files:     []string{"Runfile/"},
			wantErr:   true,
			errSubstr: "is a directory",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			for _, name := range tt.files {
				path := filepath.Join(dir, name)
				if strings.HasSuffix(name, "/") {
					if err := os.Mkdir(path, 0o755); err != nil {
						t.Fatalf("failed to create directory: %v", err)
					}
					continue
				}
				if err := os.WriteFile(path, []byte("tasks: {}"), 0o644); err != nil {
					t.Fatalf("failed to create file: %v", err)
				}
			}

			got, err := getRunfilePath(dir)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				if errors.Is(err, ErrRunfileNotFound) && tt.errSubstr != "" {
					t.Fatalf("expected error containing %q, got ErrRunfileNotFound", tt.errSubstr)
				}
				if tt.errSubstr != "" && !strings.Contains(err.Error(), tt.errSubstr) {
					t.Fatalf("expected error containing %q, got %q", tt.errSubstr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			want := filepath.Join(dir, tt.wantFile)
			if got != want {
				t.Fatalf("expected %q, got %q", want, got)
			}
		})
	}
}

func TestInitRunfile_Create(t *testing.T) {
	t.Run("no_runfile_creates_template", func(t *testing.T) {
		dir := t.TempDir()

		path, created, err := initRunfile(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !created {
			t.Fatal("expected created=true, got false")
		}

		wantPath := filepath.Join(dir, "Runfile.yml")
		if path != wantPath {
			t.Fatalf("expected path %q, got %q", wantPath, path)
		}

		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read scaffolded Runfile: %v", err)
		}
		if string(content) != string(runfileTemplate) {
			t.Fatal("scaffolded Runfile does not match the embedded template")
		}
	})

	existing := []string{"Runfile", "Runfile.yml", "Runfile.yaml"}
	for _, name := range existing {
		t.Run(strings.ToLower(name)+"_exists_not_overwritten", func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, name)
			original := "tasks:\n  mine:\n    cmd:\n      - echo custom\n"
			if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
				t.Fatalf("failed to create existing Runfile: %v", err)
			}

			gotPath, created, err := initRunfile(dir)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if created {
				t.Fatal("expected created=false, got true")
			}
			if gotPath != path {
				t.Fatalf("expected path %q, got %q", path, gotPath)
			}

			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read existing Runfile: %v", err)
			}
			if string(content) != original {
				t.Fatal("existing Runfile was overwritten")
			}

			if name != "Runfile.yml" {
				if _, err := os.Stat(filepath.Join(dir, "Runfile.yml")); !os.IsNotExist(err) {
					t.Fatal("init must not create Runfile.yml when another Runfile exists")
				}
			}
		})
	}

	t.Run("runfile_directory_errors", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "Runfile"), 0o755); err != nil {
			t.Fatalf("failed to create directory: %v", err)
		}

		if _, _, err := initRunfile(dir); err == nil {
			t.Fatal("expected an error, got nil")
		}
	})
}

func TestRunCommand_Builtins(t *testing.T) {
	t.Run("init_creates_runfile", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)

		var out bytes.Buffer
		if code := run(context.Background(), []string{"run", "--init"}, &out); code != 0 {
			t.Fatalf("expected exit code 0, got %d", code)
		}

		path := filepath.Join(dir, "Runfile.yml")
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected Runfile.yml to exist: %v", err)
		}
		if !strings.Contains(out.String(), "Created "+path) {
			t.Fatalf("expected creation message, got %q", out.String())
		}
	})

	t.Run("init_existing_is_idempotent", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)

		var first bytes.Buffer
		if code := run(context.Background(), []string{"run", "--init"}, &first); code != 0 {
			t.Fatalf("first init: expected exit code 0, got %d", code)
		}

		var second bytes.Buffer
		if code := run(context.Background(), []string{"run", "--init"}, &second); code != 0 {
			t.Fatalf("second init: expected exit code 0, got %d", code)
		}
		if !strings.Contains(second.String(), "Runfile already exists") {
			t.Fatalf("expected already-exists message, got %q", second.String())
		}
	})

	for _, flag := range []string{"--doc", "--docs"} {
		t.Run(strings.TrimPrefix(flag, "--")+"_prints_reference", func(t *testing.T) {
			var out bytes.Buffer
			if code := run(context.Background(), []string{"run", flag}, &out); code != 0 {
				t.Fatalf("expected exit code 0, got %d", code)
			}

			got := out.String()
			if got != runfileDocs {
				t.Fatal("printed docs do not match the embedded reference")
			}
		})
	}

	t.Run("init_and_doc_together_rejected", func(t *testing.T) {
		var out bytes.Buffer
		if code := run(context.Background(), []string{"run", "--init", "--doc"}, &out); code != 1 {
			t.Fatalf("expected exit code 1, got %d", code)
		}
	})

	t.Run("no_args_prints_help", func(t *testing.T) {
		var out bytes.Buffer
		if code := run(context.Background(), []string{"run"}, &out); code != 0 {
			t.Fatalf("expected exit code 0, got %d", code)
		}
	})
}

func TestRunCommand_BuiltinNames_RunUserTasks(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran.txt")
	path := filepath.Join(dir, "Runfile.yml")

	fixture := fmt.Sprintf(`
tasks:
  init:
    cmd:
      - echo init >> %[1]q
  doc:
    cmd:
      - echo doc >> %[1]q
  docs:
    cmd:
      - echo docs >> %[1]q
`, marker)

	if err := os.WriteFile(path, []byte(fixture), 0o644); err != nil {
		t.Fatalf("failed to write fixture Runfile: %v", err)
	}

	for _, task := range []string{"init", "doc", "docs"} {
		t.Run(task+"_task_runs", func(t *testing.T) {
			var out bytes.Buffer
			if code := run(context.Background(), []string{"run", "-f", path, task}, &out); code != 0 {
				t.Fatalf("expected exit code 0, got %d", code)
			}
		})
	}

	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("failed to read marker file: %v", err)
	}

	want := "init\ndoc\ndocs\n"
	if string(got) != want {
		t.Fatalf("expected tasks to run, got marker contents %q", got)
	}
}

func TestRunCommand_RawArgs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Runfile.yml")
	dumpFile := filepath.Join(dir, "dump.txt")
	envFile := filepath.Join(dir, "env.txt")

	fixture := `
tasks:
  dump:
    cmd:
      - 'printf "%s|%s|%s|%s|%s|%s\n" "$1" "$2" "$#" "$ARG_1" "$ARG_2" "$ARG_COUNT" >> dump.txt'

  parent:
    cmd:
      - run: dump

  envdump:
    cmd:
      - 'echo "$REGION" >> env.txt'
`

	if err := os.WriteFile(path, []byte(fixture), 0o644); err != nil {
		t.Fatalf("failed to write fixture Runfile: %v", err)
	}

	readDump := func(t *testing.T) string {
		t.Helper()
		b, err := os.ReadFile(dumpFile)
		if err != nil {
			t.Fatalf("failed to read dump file: %v", err)
		}
		return string(b)
	}

	tests := []struct {
		name   string
		args   []string
		expect string
	}{
		{
			name:   "after_separator_forwards_args",
			args:   []string{"dump", "--", "one", "two"},
			expect: "one|two|2|one|two|2\n",
		},
		{
			name:   "env_override_before_separator",
			args:   []string{"dump", "REGION=us-east-1", "--", "one", "two"},
			expect: "one|two|2|one|two|2\n",
		},
		{
			name:   "env_override_after_separator_is_raw",
			args:   []string{"dump", "--", "k=v"},
			expect: "k=v||1|k=v||1\n",
		},
		{
			name:   "debug_after_separator_is_raw",
			args:   []string{"dump", "--", "--debug"},
			expect: "--debug||1|--debug||1\n",
		},
		{
			name:   "flag_like_args_after_separator",
			args:   []string{"dump", "--", "--verbose", "-x"},
			expect: "--verbose|-x|2|--verbose|-x|2\n",
		},
		{
			name:   "literal_separator_forwarded",
			args:   []string{"dump", "--", "--"},
			expect: "--||1|--||1\n",
		},
		{
			name:   "multiple_separators_forwarded",
			args:   []string{"dump", "--", "--", "--verbose"},
			expect: "--|--verbose|2|--|--verbose|2\n",
		},
		{
			name:   "mixed_tokens_after_separator_raw",
			args:   []string{"dump", "A=1", "--debug", "--", "B=2", "--", "--flag"},
			expect: "B=2|--|3|B=2|--|3\n",
		},
		{
			name:   "empty_arg_preserved",
			args:   []string{"dump", "--", ""},
			expect: "||1|||1\n",
		},
		{
			name:   "invoked_task_inherits_args",
			args:   []string{"parent", "--", "one", "two"},
			expect: "one|two|2|one|two|2\n",
		},
		{
			name:   "no_args_empty",
			args:   []string{"dump"},
			expect: "||0|||0\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.Remove(dumpFile); err != nil && !os.IsNotExist(err) {
				t.Fatalf("failed to reset dump file: %v", err)
			}

			runArgs := append([]string{"run", "-f", path}, tt.args...)
			var out bytes.Buffer
			if code := run(context.Background(), runArgs, &out); code != 0 {
				t.Fatalf("expected exit code 0, got %d", code)
			}

			if got := readDump(t); got != tt.expect {
				t.Fatalf("expected %q, got %q", tt.expect, got)
			}
		})
	}

	t.Run("bare_token_rejected", func(t *testing.T) {
		var out bytes.Buffer
		if code := run(context.Background(), []string{"run", "-f", path, "dump", "one", "two"}, &out); code != 1 {
			t.Fatalf("expected exit code 1, got %d", code)
		}
	})

	t.Run("env_override_exported", func(t *testing.T) {
		if err := os.Remove(envFile); err != nil && !os.IsNotExist(err) {
			t.Fatalf("failed to reset env file: %v", err)
		}

		var out bytes.Buffer
		if code := run(context.Background(), []string{"run", "-f", path, "envdump", "REGION=eu-west-1"}, &out); code != 0 {
			t.Fatalf("expected exit code 0, got %d", code)
		}

		b, err := os.ReadFile(envFile)
		if err != nil {
			t.Fatalf("failed to read env file: %v", err)
		}
		if got := string(b); got != "eu-west-1\n" {
			t.Fatalf("expected env override to be exported, got %q", got)
		}
	})
}

func TestRunCommand_WithArgs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Runfile.yml")
	dumpFile := filepath.Join(dir, "dump.txt")

	fixture := `
tasks:
  dump:
    cmd:
      - 'printf "%s|%s|%s|%s\n" "$*" "$ARG_COUNT" "$ARG_1" "$RUNFILE_TEST_REGION" >> dump.txt'

  explicit:
    cmd:
      - run: dump
        withArgs: ["one", "two words"]

  inherited:
    cmd:
      - run: dump

  cleared:
    cmd:
      - run: dump
        withArgs: []

  literal-dash:
    cmd:
      - run: dump
        withArgs: ["--"]

  with-env:
    cmd:
      - run: dump
        env:
          RUNFILE_TEST_REGION: us
        withArgs: ["x"]

  invalid:
    cmd:
      - cmd: echo hi
        withArgs: ["x"]
`

	if err := os.WriteFile(path, []byte(fixture), 0o644); err != nil {
		t.Fatalf("failed to write fixture Runfile: %v", err)
	}

	if err := os.Unsetenv("RUNFILE_TEST_REGION"); err != nil {
		t.Fatalf("failed to unset env: %v", err)
	}

	tests := []struct {
		name   string
		args   []string
		expect string
	}{
		{
			name:   "explicit_args_forwarded",
			args:   []string{"explicit"},
			expect: "one two words|2|one|\n",
		},
		{
			name:   "replaces_inherited_args",
			args:   []string{"explicit", "--", "ignored"},
			expect: "one two words|2|one|\n",
		},
		{
			name:   "absent_inherits_args",
			args:   []string{"inherited", "--", "a", "b"},
			expect: "a b|2|a|\n",
		},
		{
			name:   "empty_clears_args",
			args:   []string{"cleared", "--", "a", "b"},
			expect: "|0||\n",
		},
		{
			name:   "literal_separator_forwarded",
			args:   []string{"literal-dash"},
			expect: "--|1|--|\n",
		},
		{
			name:   "composes_with_env",
			args:   []string{"with-env", "--", "ignored"},
			expect: "x|1|x|us\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.Remove(dumpFile); err != nil && !os.IsNotExist(err) {
				t.Fatalf("failed to reset dump file: %v", err)
			}

			runArgs := append([]string{"run", "-f", path}, tt.args...)
			var out bytes.Buffer
			if code := run(context.Background(), runArgs, &out); code != 0 {
				t.Fatalf("expected exit code 0, got %d", code)
			}

			b, err := os.ReadFile(dumpFile)
			if err != nil {
				t.Fatalf("failed to read dump file: %v", err)
			}
			if got := string(b); got != tt.expect {
				t.Fatalf("expected %q, got %q", tt.expect, got)
			}
		})
	}

	t.Run("cmd_object_rejected", func(t *testing.T) {
		var out bytes.Buffer
		if code := run(context.Background(), []string{"run", "-f", path, "invalid"}, &out); code != 1 {
			t.Fatalf("expected exit code 1, got %d", code)
		}
	})
}

func TestRunCommand_ExitCodes(t *testing.T) {
	const fixture = `
tasks:
  ok:
    cmd:
      - echo ok

  fail:
    cmd:
      - exit 7

  required:
    env:
      RUNFILE_TEST_MUST_SET:
        required: true
    cmd:
      - echo hi

  slow:
    cmd:
      - sleep 5
`

	dir := t.TempDir()
	path := filepath.Join(dir, "Runfile.yml")
	if err := os.WriteFile(path, []byte(fixture), 0o644); err != nil {
		t.Fatalf("failed to write fixture Runfile: %v", err)
	}

	if err := os.Unsetenv("RUNFILE_TEST_MUST_SET"); err != nil {
		t.Fatalf("failed to unset env: %v", err)
	}

	tests := []struct {
		name string
		args []string
		ctx  context.Context
		want int
	}{
		{
			name: "success_exits_0",
			args: []string{"run", "-f", path, "ok"},
			want: 0,
		},
		{
			name: "failing_command_exits_1",
			args: []string{"run", "-f", path, "fail"},
			want: 1,
		},
		{
			name: "unknown_task_exits_1",
			args: []string{"run", "-f", path, "no-such-task"},
			want: 1,
		},
		{
			name: "missing_required_env_exits_1",
			args: []string{"run", "-f", path, "required"},
			want: 1,
		},
		{
			name: "missing_runfile_exits_1",
			args: []string{"run", "-f", filepath.Join(dir, "missing.yml"), "ok"},
			want: 1,
		},
		{
			name: "canceled_context_exits_130",
			args: []string{"run", "-f", path, "slow"},
			ctx:  canceledContext(),
			want: 130,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}

			var out bytes.Buffer
			if got := run(ctx, tt.args, &out); got != tt.want {
				t.Fatalf("expected exit code %d, got %d", tt.want, got)
			}
		})
	}
}

func canceledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestRunfileDocs_CorePatterns(t *testing.T) {
	sections := []string{
		"# Runfile Reference",
		"## Where Runfile looks for tasks",
		"## Includes",
		"## Watch mode",
		"## Parallel tasks",
		"## Interactive tasks",
		"## Passing raw arguments",
		"### Run a task with raw arguments",
		"withArgs:",
		"ARG_COUNT",
		"ARG_1..N",
		"## Environment variables",
		"dotenv",
		"required: true",
		"run: ",
		"shell:",
		"run --init",
		"run --doc",
	}

	for _, section := range sections {
		if !strings.Contains(runfileDocs, section) {
			t.Errorf("docs are missing %q", section)
		}
	}
}

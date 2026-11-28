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

func TestGetRunfilePath(t *testing.T) {
	tests := []struct {
		name      string
		files     []string
		wantFile  string
		wantErr   bool
		errSubstr string
	}{
		{
			name:    "when no Runfile exists, it must return ErrRunfileNotFound",
			wantErr: true,
		},
		{
			name:     "when Runfile exists, it must be found",
			files:    []string{"Runfile"},
			wantFile: "Runfile",
		},
		{
			name:     "when Runfile.yml exists, it must be found",
			files:    []string{"Runfile.yml"},
			wantFile: "Runfile.yml",
		},
		{
			name:     "when Runfile.yaml exists, it must be found",
			files:    []string{"Runfile.yaml"},
			wantFile: "Runfile.yaml",
		},
		{
			name:     "when multiple Runfiles exist, Runfile must take precedence",
			files:    []string{"Runfile.yml", "Runfile", "Runfile.yaml"},
			wantFile: "Runfile",
		},
		{
			name:      "when Runfile is a directory, it must fail",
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

func TestInitRunfile(t *testing.T) {
	t.Run("when no Runfile exists, it must create Runfile.yml from the template", func(t *testing.T) {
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
		t.Run("when "+name+" already exists, it must not overwrite it", func(t *testing.T) {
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

	t.Run("when Runfile is a directory, it must fail instead of overwriting", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "Runfile"), 0o755); err != nil {
			t.Fatalf("failed to create directory: %v", err)
		}

		if _, _, err := initRunfile(dir); err == nil {
			t.Fatal("expected an error, got nil")
		}
	})
}

func TestRunCommand(t *testing.T) {
	t.Run("run --init creates a Runfile in the current directory", func(t *testing.T) {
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

	t.Run("run --init is idempotent", func(t *testing.T) {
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
		t.Run("run "+flag+" prints the reference", func(t *testing.T) {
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

	t.Run("--init and --doc cannot be combined", func(t *testing.T) {
		var out bytes.Buffer
		if code := run(context.Background(), []string{"run", "--init", "--doc"}, &out); code != 1 {
			t.Fatalf("expected exit code 1, got %d", code)
		}
	})

	t.Run("running with no arguments prints help and succeeds", func(t *testing.T) {
		var out bytes.Buffer
		if code := run(context.Background(), []string{"run"}, &out); code != 0 {
			t.Fatalf("expected exit code 0, got %d", code)
		}
	})
}

func TestBuiltinFlagsDoNotShadowTaskNames(t *testing.T) {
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
		t.Run("task named "+task+" runs normally", func(t *testing.T) {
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

func TestTaskArguments(t *testing.T) {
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
			name:   "everything after -- is a raw argument",
			args:   []string{"dump", "--", "one", "two"},
			expect: "one|two|2|one|two|2\n",
		},
		{
			name:   "KEY=value stays an env override and is not an argument",
			args:   []string{"dump", "REGION=us-east-1", "--", "one", "two"},
			expect: "one|two|2|one|two|2\n",
		},
		{
			name:   "KEY=value after -- is a literal argument",
			args:   []string{"dump", "--", "k=v"},
			expect: "k=v||1|k=v||1\n",
		},
		{
			name:   "--debug after -- is a literal argument",
			args:   []string{"dump", "--", "--debug"},
			expect: "--debug||1|--debug||1\n",
		},
		{
			name:   "flag-like args after -- are literal arguments",
			args:   []string{"dump", "--", "--verbose", "-x"},
			expect: "--verbose|-x|2|--verbose|-x|2\n",
		},
		{
			name:   "invoked tasks inherit raw arguments",
			args:   []string{"parent", "--", "one", "two"},
			expect: "one|two|2|one|two|2\n",
		},
		{
			name:   "when no arguments are given, positional params are empty",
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

	t.Run("bare tokens are rejected in favor of --", func(t *testing.T) {
		var out bytes.Buffer
		if code := run(context.Background(), []string{"run", "-f", path, "dump", "one", "two"}, &out); code != 1 {
			t.Fatalf("expected exit code 1, got %d", code)
		}
	})

	t.Run("KEY=value overrides are still exported to the task env", func(t *testing.T) {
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

func TestWithArgs(t *testing.T) {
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
			name:   "withArgs passes explicit raw arguments to the child",
			args:   []string{"explicit"},
			expect: "one two words|2|one|\n",
		},
		{
			name:   "withArgs replaces inherited arguments",
			args:   []string{"explicit", "--", "ignored"},
			expect: "one two words|2|one|\n",
		},
		{
			name:   "without withArgs, raw arguments are inherited",
			args:   []string{"inherited", "--", "a", "b"},
			expect: "a b|2|a|\n",
		},
		{
			name:   "an empty withArgs clears inherited arguments",
			args:   []string{"cleared", "--", "a", "b"},
			expect: "|0||\n",
		},
		{
			name:   "withArgs composes with command env overrides",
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

	t.Run("withArgs on a cmd object is rejected", func(t *testing.T) {
		var out bytes.Buffer
		if code := run(context.Background(), []string{"run", "-f", path, "invalid"}, &out); code != 1 {
			t.Fatalf("expected exit code 1, got %d", code)
		}
	})
}

func TestRunCommandExitCodes(t *testing.T) {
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
			name: "successful task exits 0",
			args: []string{"run", "-f", path, "ok"},
			want: 0,
		},
		{
			name: "failing command exits 1",
			args: []string{"run", "-f", path, "fail"},
			want: 1,
		},
		{
			name: "unknown task exits 1",
			args: []string{"run", "-f", path, "no-such-task"},
			want: 1,
		},
		{
			name: "missing required env exits 1",
			args: []string{"run", "-f", path, "required"},
			want: 1,
		},
		{
			name: "missing Runfile exits 1",
			args: []string{"run", "-f", filepath.Join(dir, "missing.yml"), "ok"},
			want: 1,
		},
		{
			name: "canceled context exits 130",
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

func TestRunfileDocsCoverCorePatterns(t *testing.T) {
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

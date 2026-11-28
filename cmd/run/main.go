package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/muesli/termenv"
	"github.com/nxtcoder17/fastlog"
	"github.com/nxtcoder17/go.errors"
	"github.com/nxtcoder17/runfile/pkg/runfile"
	"github.com/urfave/cli/v3"
	term "golang.org/x/term"
)

var Version string

//go:embed completions/run.fish
var shellCompletionFISH string

//go:embed completions/run.bash
var shellCompletionBASH string

//go:embed completions/run.zsh
var shellCompletionZSH string

//go:embed completions/run.ps
var shellCompletionPS string

//go:embed Runfile.template.yml
var runfileTemplate []byte

//go:embed Runfile.docs.md
var runfileDocs string

func main() {
	if Version == "" {
		Version = fmt.Sprintf("nightly | %s", time.Now().Format(time.RFC3339))
	}

	// Detect terminal theme early, before any subprocesses run.
	// This prevents ANSI response sequences from leaking onto stdin.
	// Uses stderr for probing since stdout may be piped/redirected.
	// When no TTY is available, RUNFILE_THEME stays unset and highlighting is skipped.
	if os.Getenv("RUNFILE_THEME") == "" {
		if term.IsTerminal(int(os.Stderr.Fd())) {
			theme := "dark"
			if !termenv.NewOutput(os.Stderr).HasDarkBackground() {
				theme = "light"
			}
			os.Setenv("RUNFILE_THEME", theme)
		}
	}

	ctx, cf := signal.NotifyContext(context.TODO(), syscall.SIGINT, syscall.SIGTERM)
	defer cf()

	os.Exit(run(ctx, os.Args, os.Stdout))
}

func run(ctx context.Context, args []string, stdout io.Writer) int {
	cmd := cli.Command{
		Name:        "run",
		Version:     Version,
		Writer:      stdout,
		Description: "A simple task runner",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:      "file",
				Aliases:   []string{"f"},
				TakesFile: true,
				Value:     "",
			},

			&cli.BoolFlag{
				Name:    "parallel",
				Aliases: []string{"p"},
				Value:   false,
			},

			&cli.BoolFlag{
				Name:    "watch",
				Aliases: []string{"w"},
				Value:   false,
			},

			&cli.BoolFlag{
				Name:  "debug",
				Value: false,
				Action: func(ctx context.Context, c *cli.Command, b bool) error {
					v := "false"
					if b {
						v = "true"
					}
					os.Setenv("RUNFILE_DEBUG", v)
					return nil
				},
			},

			&cli.BoolFlag{
				Name:    "list",
				Value:   false,
				Aliases: []string{"l"},
			},

			&cli.BoolFlag{
				Name:  "debug-env",
				Value: false,
			},

			&cli.BoolFlag{
				Name:  "init",
				Usage: "scaffold a Runfile.yml in the current directory",
				Value: false,
			},

			&cli.BoolFlag{
				Name:    "doc",
				Aliases: []string{"docs"},
				Usage:   "print the Runfile reference and copy-paste examples",
				Value:   false,
			},
		},

		// ShellCompletionCommandName: "completion:shell",
		EnableShellCompletion: true,

		// DefaultCommand:             "help",
		ShellComplete: func(ctx context.Context, c *cli.Command) {
			if c.NArg() > 0 {
				return
			}

			// runfilePath, err := locateRunfile(c)
			// if err != nil {
			// 	slog.Error("locating runfile", "err", err)
			// 	panic(err)
			// }

			// generateShellCompletion(ctx, c.Root().Writer, runfilePath)
		},

		Commands: []*cli.Command{
			{
				Name:                  "shell:completion",
				Usage:                 "[shell]",
				EnableShellCompletion: false,
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.NArg() == 0 {
						for _, shell := range []string{"fish", "bash", "zsh", "powershell"} {
							fmt.Fprintf(c.Writer, "%s\n", shell)
						}
						return nil
					}

					switch c.Args().First() {
					case "fish":
						fmt.Fprint(c.Writer, shellCompletionFISH)
					case "bash":
						fmt.Fprint(c.Writer, shellCompletionBASH)
					case "zsh":
						fmt.Fprint(c.Writer, shellCompletionZSH)
					case "ps":
						fmt.Fprint(c.Writer, shellCompletionPS)
					}

					return nil
				},
			},
		},

		Suggest: true,

		// Errors are returned to run(), which decides the process exit code.
		// Without this, cli would call os.Exit itself for *exec.ExitError
		// (it satisfies cli.ExitCoder).
		ExitErrHandler: func(ctx context.Context, cmd *cli.Command, err error) {},

		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Bool("init") && c.Bool("doc") {
				return fmt.Errorf("--init and --doc cannot be used together")
			}

			if c.Bool("init") {
				if c.NArg() > 0 {
					return fmt.Errorf("--init does not accept task arguments")
				}

				dir, err := os.Getwd()
				if err != nil {
					return err
				}

				runfilePath, created, err := initRunfile(dir)
				if err != nil {
					return err
				}

				if created {
					fmt.Fprintf(c.Writer, "Created %s\n", runfilePath)
				} else {
					fmt.Fprintf(c.Writer, "Runfile already exists: %s\n", runfilePath)
				}

				return nil
			}

			if c.Bool("doc") {
				if c.NArg() > 0 {
					return fmt.Errorf("--doc does not accept task arguments")
				}

				fmt.Fprint(c.Writer, runfileDocs)
				return nil
			}

			parallel := c.Bool("parallel")
			watch := c.Bool("watch")
			debug := c.Bool("debug")

			showList := c.Bool("list")
			if showList {
				// runfilePath, err := locateRunfile(c)
				// if err != nil {
				// 	slog.Error("locating runfile, got", "err", err)
				// 	return err
				// }
				// return generateShellCompletion(ctx, c.Root().Writer, runfilePath)
			}

			kv := make(map[string]string)

			// INFO: for supporting flags that have been suffixed post arguments
			positional := make([]string, 0, len(c.Args().Slice()))
			passthrough := make([]string, 0)
			afterDashDash := false

			for _, arg := range c.Args().Slice() {
				if arg == "--" {
					afterDashDash = true
					continue
				}

				if afterDashDash {
					passthrough = append(passthrough, arg)
					continue
				}

				if arg == "--debug" {
					debug = true
					continue
				}

				sp := strings.SplitN(arg, "=", 2)
				if len(sp) == 2 {
					kv[sp[0]] = sp[1]
					continue
				}

				positional = append(positional, arg)
			}

			if len(positional) == 0 {
				c.Command("help").Run(ctx, nil)
				return nil
			}

			if len(positional) > 1 {
				return fmt.Errorf("unexpected argument %q: pass raw arguments after -- (e.g. run %s -- %s)", positional[1], positional[0], positional[1])
			}

			task := positional[0]
			taskArgs := passthrough

			if parallel && watch {
				return fmt.Errorf("parallel and watch can't be set together")
			}

			logger := fastlog.New().DebugMode(debug).SkipCallerFrames(1).Timestamp(true).Console()
			slog.SetDefault(logger.Slog())
			fastlog.SetDefaultLogger(logger)

			runfilePath, err := locateRunfile(c)
			if err != nil {
				slog.Error("locating runfile, got", "err", err)
				return err
			}

			if err := runfile.RunTask(ctx, runfilePath, task, kv, taskArgs); err != nil {
				return err
			}

			return nil
		},
	}

	for _, sub := range cmd.Commands {
		sub.Writer = stdout
	}

	if err := cmd.Run(ctx, args); err != nil {
		if errors.Is(err, context.Canceled) {
			return 130
		}

		if err2, ok := err.(*errors.Error); ok {
			slog.Error("failed to run task", err2.AsKeyValues()...)
		} else {
			slog.Error("failed to run task", "err", err)
		}

		return 1
	}

	return 0
}

var ErrRunfileNotFound = fmt.Errorf("failed to locate your nearest Runfile")

// initRunfile scaffolds a Runfile.yml in dir. It reports whether a new file was
// created; when a Runfile already exists, it returns its path and created=false.
func initRunfile(dir string) (path string, created bool, err error) {
	existing, err := getRunfilePath(dir)
	switch {
	case err == nil:
		return existing, false, nil
	case !errors.Is(err, ErrRunfileNotFound):
		return "", false, err
	}

	runfilePath := filepath.Join(dir, "Runfile.yml")
	if err := os.WriteFile(runfilePath, runfileTemplate, 0o644); err != nil {
		return "", false, errors.New("failed to write Runfile template").Wrap(err)
	}

	return runfilePath, true, nil
}

func getRunfilePath(dir string) (string, error) {
	runfileNames := []string{
		"Runfile",
		"Runfile.yml",
		"Runfile.yaml",
	}

	for _, f := range runfileNames {
		stat, err := os.Stat(filepath.Join(dir, f))
		if err != nil {
			if !os.IsNotExist(err) {
				return "", err
			}
			continue
		}

		if stat.IsDir() {
			return "", fmt.Errorf("%s is a directory", filepath.Join(dir, f))
		}

		return filepath.Join(dir, f), nil
	}

	return "", ErrRunfileNotFound
}

func locateRunfile(c *cli.Command) (string, error) {
	switch {
	case c.IsSet("file"):
		return c.String("file"), nil
	default:
		dir, err := os.Getwd()
		if err != nil {
			return "", err
		}

		oldDir := ""

		for oldDir != dir {
			fp, err := getRunfilePath(dir)
			if err != nil {
				if errors.Is(err, ErrRunfileNotFound) {
					// Not found in this dir, try parent
					oldDir = dir
					dir = filepath.Dir(dir)
					continue
				}
				// Some other error
				return "", err
			}

			return fp, nil
		}

		return "", ErrRunfileNotFound
	}
}

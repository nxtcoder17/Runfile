# Runfile Reference

A Runfile is a YAML file that describes tasks you can run with `run <task>`.
Everything below is copy-paste ready: drop a snippet into your `Runfile.yml`
and run it.

## Where Runfile looks for tasks

`run` looks for the nearest Runfile, walking up from the current directory:

1. `./Runfile`
2. `./Runfile.yml`
3. `./Runfile.yaml`
4. ...then the same names in each parent directory

Use `-f` / `--file` to point at a specific file instead:

```bash
run -f ./path/to/Runfile.yml hello
```

Scaffold a starter file in the current directory:

```bash
run --init
```

## Anatomy of a Runfile

```yaml
includes: {}        # import tasks from other Runfiles
env: {}             # environment variables shared by every task
dotenv: []          # .env files shared by every task
tasks: {}           # your tasks
```

`tasks` is the only required section. Relative paths in `dotenv`, `dir`, and
`includes.*.runfile` are resolved relative to the directory of the Runfile
that declares them.

## Tasks

Every task supports these fields:

| Field         | Type            | Default | Description                                              |
| ------------- | --------------- | ------- | -------------------------------------------------------- |
| `cmd`         | list            | -       | Commands to run, in order                                |
| `shell`       | string or list  | `sh`    | Interpreter used for `cmd` strings                       |
| `env`         | map             | -       | Task-scoped environment variables                        |
| `dotenv`      | list            | -       | .env files loaded for this task                          |
| `dir`         | string          | `.`     | Working directory for the task                           |
| `watch`       | object          | -       | Re-run the task when files change                        |
| `parallel`    | bool            | `false` | Run this task's commands concurrently                    |
| `interactive` | bool            | `false` | Attach stdin so the command can prompt the user          |
| `silent`      | bool            | `false` | Hide the command preview before executing                |

### Hello world

```yaml
tasks:
  hello:
    cmd:
      - echo "hello world"
```

```bash
run hello
```

### Multiple commands

Commands run sequentially; the task stops at the first failure.

```yaml
tasks:
  build:
    cmd:
      - echo "building..."
      - go build ./...
      - echo "done"
```

### Multi-line commands

Use YAML block scalars for shell scripts:

```yaml
tasks:
  release:
    cmd:
      - |+
        for f in $(git ls-files '*.go'); do
          gofmt -l "$f"
        done
        echo "format check complete"
```

## Environment variables

### Global env

```yaml
env:
  APP_NAME: myapp
  LOG_LEVEL: info

tasks:
  show:
    cmd:
      - echo "$APP_NAME runs at $LOG_LEVEL"
```

### Task env

Task env applies to that task and is inherited by tasks it invokes. Inherited
values take precedence over the invoked task's own env.

```yaml
tasks:
  test:
    env:
      GOFLAGS: -count=1
      CGO_ENABLED: "0"
    cmd:
      - go test ./...
```

### Dynamic env (run a command to compute the value)

Any supported shell alias can be used as the key: `sh`, `bash`, `zsh`,
`python`, `node`, `ruby`, `perl`, `php`, `lua`, `elixir`, `clojure`,
`powershell`, `haskell`, `rust`.

```yaml
env:
  GIT_SHA:
    sh: git rev-parse --short HEAD
  NODE_VERSION:
    node: console.log(process.version)

tasks:
  build:
    cmd:
      - echo "building $GIT_SHA on $NODE_VERSION"
```

### Required env (fail early if missing)

```yaml
tasks:
  deploy:
    env:
      API_TOKEN:
        required: true
    cmd:
      - echo "token is set, deploying"
```

If `API_TOKEN` is not set, `run deploy` fails before any command runs.

> YAML tip: commands are plain scalars, so a `: ` inside an unquoted command
> starts a mapping. Quote the whole command if you need one, e.g.
> `- 'echo "${API_TOKEN: -4}"'`.

### dotenv files

```yaml
dotenv:
  - .env
  - .secrets/local.env

tasks:
  show:
    cmd:
      - echo "$SECRET_KEY"
```

Task-level dotenv:

```yaml
tasks:
  deploy:
    dotenv:
      - .secrets/prod.env
    cmd:
      - ./deploy.sh
```

### Overriding from the CLI

Pass `KEY=value` pairs after the task name:

```bash
run build GOFLAGS=-count=1 APP_NAME=nightly
```

Precedence, highest first:

1. Process environment
2. CLI `KEY=value` overrides
3. Enclosing task env (when one task runs another)
4. Task `env`
5. Command-level `env` (see command objects below)
6. `dotenv` files
7. Global `env`

Existing values are never overwritten by lower-priority sources.

## Shells

Without `shell`, commands are executed with `sh -c`.

Built-in aliases:

```yaml
tasks:
  with-bash:
    shell: bash
    cmd:
      - echo "from bash"

  with-python:
    shell: python
    cmd:
      - import os; print("pid", os.getpid())

  with-node:
    shell: node
    cmd:
      - console.log("from node")
```

For any interpreter not in the alias list, pass an explicit argv list:

```yaml
tasks:
  with-deno:
    shell: ["deno", "eval"]
    cmd:
      - console.log("from deno")
```

## Command objects

A command is normally a string. Use an object when you need to run another
task, inject per-command environment variables, or pass raw arguments to an
invoked task.

### Run another task

```yaml
tasks:
  generate:
    cmd:
      - echo "generating code"

  build:
    cmd:
      - run: generate
      - go build ./...
```

### Run a task with extra env

The injected env is visible to the called task and its children.

```yaml
tasks:
  echo-env:
    cmd:
      - echo "mode=$MODE"

  dev:
    cmd:
      - run: echo-env
        env:
          MODE: development
      - run: echo-env
        env:
          MODE: production
```

### Run a task with raw arguments

`withArgs` replaces the raw arguments a `run:` call inherits from its parent.
It only applies to `run:` commands.

```yaml
tasks:
  test:
    cmd:
      - echo "flags=$@"
      - go test ./... "$@"

  unit:
    cmd:
      - run: test
        withArgs: ["-run", "Unit"]

  integration:
    cmd:
      - run: test
        withArgs: ["-run", "Integration"]

  fresh:
    cmd:
      - run: test
        withArgs: []
```

`run unit -- ignored` still runs `test` with `-run Unit` only, because
`withArgs` replaces inherited arguments. Use `withArgs: []` to clear them
completely. Values are literal, so `withArgs: ["--"]` passes a literal `--`.

### Run a command with extra env

```yaml
tasks:
  show:
    cmd:
      - cmd: echo "token=$TOKEN"
        env:
          TOKEN: local-only
```

### Circular task references are rejected

This fails with `Circular Task Dependency: a -> b -> a`:

```yaml
tasks:
  a:
    cmd:
      - run: b
  b:
    cmd:
      - run: a
```

## Includes (monorepos and shared task libraries)

Import tasks from other Runfiles. Each include gets a namespace: imported
task `echo` from include `backend` becomes `backend:echo`.

`./Runfile.yml`:

```yaml
includes:
  backend:
    runfile: ./backend/Runfile.yml
  frontend:
    runfile: ./frontend/Runfile.yml

tasks:
  all-tests:
    cmd:
      - run: backend:test
      - run: frontend:test
```

`./backend/Runfile.yml`:

```yaml
tasks:
  test:
    cmd:
      - echo "testing backend"
```

Behavior worth knowing:

- Imported task names are always prefixed: `run backend:test`.
- Paths inside the included file (`dir`, `dotenv`) are resolved relative to
  the included Runfile, not the root one.
- The included file's global `env` and `dotenv` are merged into the root.
  Keep env keys unique across includes: on a collision the winner is not
  deterministic.
- A `run:` reference inside an included file is automatically prefixed, so
  `backend`'s `test` can call its own `build` as `run: build`.
- `includes` are one level deep; included files cannot include further files.

## Watch mode (hot reload)

Set `watch.enabled: true` on a task, then run it normally:

```yaml
tasks:
  serve:
    watch:
      enabled: true
      dirs:
        - .
      ignoreDirs:
        - .git
        - node_modules
      extensions:
        - .go
        - .html
      ignoreExtensions:
        - .tmp
    cmd:
      - go run ./cmd/server
```

`run serve` starts the command, watches the configured paths, and re-runs it
after changes (debounced). Press Ctrl+C to stop.

Watch fields:

| Field              | Default | Description                                  |
| ------------------ | ------- | -------------------------------------------- |
| `enabled`          | `false` | Turn watching on                            |
| `dirs`             | `.`     | Directories to watch                         |
| `ignoreDirs`       | -       | Directories to skip                          |
| `extensions`       | all     | Only react to these extensions (e.g. `.go`)  |
| `ignoreExtensions` | -       | Ignore these extensions                      |

A common pattern is pairing a watcher with parallel asset builds:

```yaml
tasks:
  dev:
    parallel: true
    cmd:
      - run: serve
      - run: css
      - run: templates
```

## Parallel tasks

With `parallel: true`, all commands and task references in the task start
concurrently. The task waits for all of them to finish.

```yaml
tasks:
  first:
    cmd:
      - sleep 1
      - echo "first done"

  second:
    cmd:
      - echo "second done"

  everything:
    parallel: true
    cmd:
      - run: first
      - run: second
```

Parallel is per task. A parallel task referenced from a sequential task still
runs its own commands concurrently.

## Interactive tasks

Set `interactive: true` when the program needs stdin (REPLs, prompts, TUIs):

```yaml
tasks:
  repl:
    interactive: true
    cmd:
      - node
```

```yaml
tasks:
  db-shell:
    interactive: true
    cmd:
      - psql "$DATABASE_URL"
```

## Silent tasks

`silent: true` hides the highlighted command preview but still streams output.

```yaml
tasks:
  tidy:
    silent: true
    cmd:
      - go mod tidy
```

## Working directory

`dir` is resolved relative to the Runfile that declares the task:

```yaml
tasks:
  test-frontend:
    dir: ./frontend
    cmd:
      - npm test
```

## Passing raw arguments

Named inputs are passed as `KEY=value` environment overrides (see above). For
forwarding arbitrary arguments to the command a task runs, use `--`:

```bash
run test -- -run TestFoo -count=1
run build -- --watch
```

Everything after the **first** `--` is passed verbatim to every command in the
task. Only the first `--` is a separator: later `--` tokens, `KEY=value` pairs,
and flag-looking values are ordinary arguments. Nothing after the separator is
interpreted by `run` itself. Bare tokens after the task name are rejected, so
`run task arg` is an error; use `run task -- arg`. Arguments that look like
`run`'s own flags (including `--debug`) must also come after `--`.

For shell tasks, raw arguments are available as positional parameters:

```yaml
tasks:
  test:
    cmd:
      - echo "first=$1 all=$@ count=$#"
      - go test ./... "$@"
```

```bash
run test -- -run TestFoo
# first=-run all=-run TestFoo count=2
```

They are also exported as environment variables for any interpreter:

| Variable    | Value                      |
| ----------- | -------------------------- |
| `ARG_COUNT` | number of raw arguments    |
| `ARG_1..N`  | one variable per argument  |

`ARG_COUNT` and `ARG_N` are reserved: they always reflect the current raw
arguments, even when zero.

```yaml
tasks:
  show:
    shell: python
    cmd:
      - import os; print(os.environ["ARG_1"])
```

`python -c` also exposes them in `sys.argv[1:]`, and `node -e` in
`process.argv.slice(1)`.

Raw arguments are inherited by tasks invoked with `run:`. A call can replace
them with `withArgs:` (see Command objects). Raw arguments are visible in
shell history and process listings, so do not pass secrets this way — use
`env` or `dotenv` for those.

## A realistic project Runfile

```yaml
includes:
  shared:
    runfile: ./.runfiles/shared.yml

env:
  APP_NAME: shop
  GOFLAGS: -count=1

dotenv:
  - .env

tasks:
  install:
    cmd:
      - go mod download
      - (cd web && npm ci)

  build:
    cmd:
      - run: install
      - go build -o ./bin/$APP_NAME ./cmd/server

  test:
    env:
      APP_ENV: test
    cmd:
      - go test ./...
      - (cd web && npm test)

  lint:
    cmd:
      - gofmt -l .
      - go vet ./...

  migrate:
    env:
      DATABASE_URL:
        required: true
    cmd:
      - go run ./cmd/migrate up

  serve:
    watch:
      enabled: true
      dirs:
        - .
        - ./web
      ignoreDirs:
        - .git
        - node_modules
      extensions:
        - .go
        - .html
        - .css
    cmd:
      - go run ./cmd/server

  assets:
    dir: ./web
    cmd:
      - npm run build:css
      - npm run build:js

  dev:
    parallel: true
    cmd:
      - run: serve
      - run: assets

  ci:
    cmd:
      - run: lint
      - run: test
      - run: build

  shell:
    interactive: true
    shell: bash
    cmd:
      - bash
```

## CLI cheat sheet

```bash
run <task>                     # run a task
run <task> KEY=value           # run with env overrides
run <task> -- -x --flag=value  # forward raw arguments
run <task> --debug             # verbose debug logs
run -f path/to/Runfile <task>  # use a specific Runfile
run --init                     # scaffold Runfile.yml in the current directory
run --doc                      # print this reference
```

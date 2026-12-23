# InstallZero

An installer engine that any project can drive with a manifest, a shared
catalog of install failures and their fixes, and a local or hosted LLM doctor
for failures the catalog does not know yet.

Status: early. A project describes its install in an `install.md` (steps
with detect, install and verify blocks); `installzero install` runs it,
records what it changed so `installzero uninstall` can undo it, and hands a
failure the catalog cannot fix to the model you choose. First in use in
[rl-roboracer](https://github.com/frenb/rl-roboracer). First target: Windows
10/11 with WSL 2, Docker Desktop and NVIDIA GPU and ML stacks; macOS and
Linux builds are published too.

## Install a project

Binaries for Windows, macOS and Linux are on the
[releases page](https://github.com/InstallZero/installzero/releases).

```text
installzero install                          run the install.md in this folder
installzero install <owner/repo[@ref]>       get the project into ~/<repo>/<repo> (git clone, or GitHub's
                                             archive when git is not installed yet) and run its install.md
installzero install ... --plan               list the steps for this machine and run nothing
installzero install ... --model <choice>     the model that fixes what the catalog cannot (asked once)
installzero install ... --agent <model>      let a model carry out the install.md (judged by each verify)
installzero install ... --plain              print every line of output instead of the live display
installzero uninstall <project> [--data]     undo what a recorded install changed
installzero uninstall --all [--self]         every recorded install, then (--self) InstallZero itself
installzero key set|remove|status <provider> hosted-model API keys, kept in the OS credential store
```

`installzero install` records what each step changes: programs and Store
apps, Windows features, WSL distros, services, scheduled tasks, PATH and
environment variables, shortcuts, new files and folders, Docker objects,
and on Linux packages, systemd units, users and files under /etc. The
uninstall runs the install.md's own uninstall blocks, then undoes those
changes, and removes the project's folder when installzero install fetched
it (kept, and the uninstall unfinished, if it holds work that is not
pushed). Data the install created (app data, databases, Docker volumes, WSL
distros, what the project keeps beside its folder) is deleted only when you
agree or pass `--data`; `--plan` shows everything first. `--self` then
removes InstallZero's folder (records, reports, downloaded models), the API
keys it saved and its sign-in entries; it refuses with `-y` while installs
are still recorded. Installs made before tracking or with `--no-track`
cannot be undone this way.

In a terminal, the running step is shown with a spinner and its latest
output; each finished step leaves one line, and the install ends with a
summary of what was done and what to do next. Output to a file or pipe,
`--plain`, `INSTALLZERO_PLAIN` or `NO_COLOR` print every line instead.

Machine-wide steps are listed first and need your yes. A step that needs a
restart of Windows stops the install and offers to continue at the next
sign-in.

## Publish installzero with your project

Attach a copy tagged with your repository to a release: opened without
arguments (double-clicked from Downloads), it asks to install your project
and then runs its install.md.

```text
installzero tag <owner/repo[@ref]> -i installzero-windows-amd64.exe -o installzero.exe
installzero tag --show installzero.exe
```

Tagging writes the project into a fixed slot in the executable; any build
can tag any platform's binary, so a Linux CI runner can tag the Windows one.
The Windows binaries (v0.1.11 and later) are code-signed by InstallZero LLC,
and tagging one keeps its signature valid: the project goes into the
signature instead, so tag the signed release binary with installzero
v0.1.11 or later. SmartScreen may still ask the user to confirm (More info,
Run anyway) while the certificate builds reputation. The macOS and Linux
binaries are not signed.

## Layout

| Path | Contents | Licence |
|---|---|---|
| `schemas/` | JSON schemas for the manifest, catalog entries, failure records and the lock file | Apache 2.0 |
| `catalog/` | One JSON file per known failure: signature pattern, diagnosis, named fix action, redacted samples | CC BY 4.0 |
| `doctor/` | Diagnoses a failed install from its logs with a local or hosted model, using the catalog and a fixed set of read-only tools | Apache 2.0 |
| `doctor/kb/` | Short articles the doctor can look up | CC BY-SA 4.0 |
| `agent/` | The probe and agent loop that work out how to install a repo and write its `install.md` | Apache 2.0 |
| `agent/eval/` | Benchmark of hard-to-install repos, WSL recipes, and the worker that runs eval jobs | Apache 2.0 |
| `console/` | Web console for queuing evals, comparing models, and reviewing losses and lessons | Apache 2.0 |
| `docs/` | Plans and design notes | Apache 2.0 |

## Licences

Code and schemas: [Apache 2.0](LICENSE). Catalog: [CC BY 4.0](catalog/LICENSE).
The InstallZero name is not licensed for use by other projects (see
[NOTICE](NOTICE)). Contributions need a DCO sign-off (see
[CONTRIBUTING.md](CONTRIBUTING.md)).

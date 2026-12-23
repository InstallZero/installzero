package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/InstallZero/installzero/internal/keystore"
	"github.com/InstallZero/installzero/internal/runner"
	"github.com/InstallZero/installzero/internal/track"
)

// leaveFolders moves this process out of any of dirs: Windows cannot delete
// a folder a process is in.
func leaveFolders(dirs ...string) {
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	for _, d := range dirs {
		if d != "" && within(cwd, d) {
			if home, err := os.UserHomeDir(); err == nil {
				os.Chdir(home)
			}
			return
		}
	}
}

const signInKey = `HKCU:\Software\Microsoft\Windows\CurrentVersion\RunOnce`

// signInEntries are the RunOnce entries that continue a paused install.
func signInEntries() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	res := runner.Local{}.Run(context.Background(), "powershell",
		"(Get-Item '"+signInKey+"' -ErrorAction SilentlyContinue).Property | Where-Object { $_ -like 'InstallZero *' }", "", time.Minute)
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(res.Out, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// uninstallSelf removes InstallZero from this machine: its folder (records,
// reports, its kept copy, downloaded models and runtimes), the API keys it
// saved and its sign-in entries.
func uninstallSelf(sd string, store track.Store, o uninstallOptions, in *bufio.Reader, stdout, stderr io.Writer) int {
	left, _ := store.List()
	var keys []string
	for _, p := range keyProviders {
		if _, err := keystore.Get(p); err == nil {
			keys = append(keys, p)
		}
	}
	entries := signInEntries()
	ents, dirErr := os.ReadDir(sd)

	fmt.Fprintln(stdout, "InstallZero itself:")
	if dirErr == nil {
		fmt.Fprintf(stdout, "  its folder %s\n", sd)
		for i, e := range ents {
			if i == 12 {
				fmt.Fprintf(stdout, "      ... and %d more\n", len(ents)-12)
				break
			}
			fmt.Fprintf(stdout, "      %s\n", e.Name())
		}
	}
	for _, p := range keys {
		fmt.Fprintf(stdout, "  the %s API key in %s\n", p, keystore.Name(p))
	}
	for _, e := range entries {
		fmt.Fprintf(stdout, "  the sign-in entry %q\n", e)
	}
	if dirErr != nil && len(keys) == 0 && len(entries) == 0 {
		fmt.Fprintln(stdout, "  nothing besides this program")
	}
	if len(left) > 0 {
		fmt.Fprintln(stdout, "\nStill installed; removing InstallZero forgets these, and they can then only be removed by hand:")
		printRecords(stdout, left)
	}
	if o.planOnly {
		return 0
	}
	switch {
	case len(left) > 0 && o.yes:
		fmt.Fprintln(stderr, "InstallZero was kept: installs are still recorded (above). Uninstall them first (installzero uninstall --all), or run without -y to remove InstallZero anyway.")
		return 1
	case !o.yes && !ask(stdout, in, "\nRemove InstallZero? [y/N] "):
		fmt.Fprintln(stdout, "Nothing changed.")
		return 1
	}

	failed := false
	for _, p := range keys {
		if err := keystore.Delete(p); err != nil && !errors.Is(err, keystore.ErrNotFound) {
			fmt.Fprintf(stdout, "  could not delete the %s API key: %v\n", p, err)
			failed = true
		}
	}
	if len(entries) > 0 {
		res := runner.Local{}.Run(context.Background(), "powershell",
			"(Get-Item '"+signInKey+"').Property | Where-Object { $_ -like 'InstallZero *' } | ForEach-Object { Remove-ItemProperty '"+signInKey+"' -Name $_ }", "", time.Minute)
		if res.Code != 0 {
			fmt.Fprintf(stdout, "  could not remove the sign-in entries: %s\n", strings.TrimSpace(res.Out))
			failed = true
		}
	}
	exe, _ := os.Executable()
	if dirErr == nil {
		leaveFolders(sd)
		os.RemoveAll(sd)
		if _, err := os.Stat(sd); err == nil {
			if runtime.GOOS == "windows" && within(exe, sd) {
				// This program is in the folder: a hidden process deletes
				// the rest once it has exited.
				res := runner.Local{}.Run(context.Background(), "powershell", fmt.Sprintf(
					`Start-Process cmd.exe -WindowStyle Hidden -ArgumentList '/c', 'ping -n 6 127.0.0.1 >nul & rmdir /s /q "%s"'`, strings.ReplaceAll(sd, "'", "''")), "", time.Minute)
				if res.Code != 0 {
					fmt.Fprintf(stdout, "  could not finish deleting %s: %s\n", sd, strings.TrimSpace(res.Out))
					failed = true
				}
			} else {
				fmt.Fprintf(stdout, "  could not delete all of %s (a file in it is in use); delete what is left by hand\n", sd)
				failed = true
			}
		}
	}
	if failed {
		return 1
	}
	fmt.Fprintln(stdout, "\nInstallZero is removed.")
	if exe != "" && !within(exe, sd) {
		fmt.Fprintf(stdout, "This program, %s, is still there; delete it when it has exited.\n", exe)
	}
	return 0
}

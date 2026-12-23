package track

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiffWindows(t *testing.T) {
	appData, local := `C:\Users\u\AppData\Roaming`, `C:\Users\u\AppData\Local`
	startup := appData + `\Microsoft\Windows\Start Menu\Programs\Startup`
	before := "top\t" + appData + "\\Code\ntop\t" + startup + "\\old.lnk\n" +
		"feature\tNetFx3\nappx\tMicrosoft.WindowsTerminal\tMicrosoft.WindowsTerminal_1.0\nwsl\tUbuntu\n"
	after := before + "top\t" + startup + "\\client.lnk\ntop\t" + appData + "\\App\ntop\tC:\\Users\\u\\OneDrive\\Desktop\\Lab.lnk\ntop\t" + local + "\\Programs\\Gym\n" +
		"feature\tVirtualMachinePlatform\nfeature\tMicrosoft-Windows-Subsystem-Linux\nappx\tCanonical.Ubuntu\tCanonical.Ubuntu_2404\nwsl\tdocker-desktop\n"
	got := map[string][]string{}
	for _, c := range Diff(parse(before), parse(after), Context{Dir: `C:\Users\u\lab\lab`, WindowsData: []string{local, appData}}) {
		got[c.Kind] = append(got[c.Kind], c.Key)
	}
	want := map[string]string{
		"file":    `C:\Users\u\AppData\Local\Programs\Gym C:\Users\u\AppData\Roaming\Microsoft\Windows\Start Menu\Programs\Startup\client.lnk C:\Users\u\OneDrive\Desktop\Lab.lnk`,
		"data":    `C:\Users\u\AppData\Roaming\App`,
		"feature": "Microsoft-Windows-Subsystem-Linux VirtualMachinePlatform",
		"appx":    "Canonical.Ubuntu",
		"wsl":     "docker-desktop",
	}
	for k, v := range want {
		if g := strings.Join(got[k], " "); g != v {
			t.Errorf("%s: got %q, want %q", k, g, v)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("unexpected %s: %v", k, got[k])
		}
	}
}

func TestUndoWindows(t *testing.T) {
	r := &Record{OS: "windows", Steps: []*StepRecord{{ID: "wsl", Changes: []Change{
		{Kind: "program", Key: `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Docker`, Info: "Docker Desktop|\"C:\\Program Files\\Docker\\uninstall.exe\" uninstall"},
		{Kind: "appx", Key: "Canonical.Ubuntu"},
		{Kind: "wsl", Key: "docker-desktop"},
		{Kind: "feature", Key: "VirtualMachinePlatform"},
	}}}}
	acts := Undo(r, UndoOptions{})
	var titles []string
	for _, a := range acts {
		titles = append(titles, a.Title)
		if strings.Contains(a.Title, "WSL distros") != a.Data {
			t.Errorf("%q: data %v", a.Title, a.Data)
		}
	}
	order := []string{"uninstall programs", "Store apps", "WSL distros", "Windows features"}
	j := 0
	for _, ti := range titles {
		if j < len(order) && strings.Contains(ti, order[j]) {
			j++
		}
	}
	if j != len(order) {
		t.Errorf("order: %q", titles)
	}
	for _, a := range Undo(r, UndoOptions{KeepPackages: true}) {
		if strings.Contains(a.Title, "Store apps") || strings.Contains(a.Title, "Windows features") || strings.Contains(a.Title, "programs") {
			t.Errorf("--keep-packages still runs %q", a.Title)
		}
	}
}

func TestUndoProject(t *testing.T) {
	home := filepath.Join(t.TempDir(), "lab")
	checkout := filepath.Join(home, "lab")
	for _, d := range []string{checkout, filepath.Join(home, "saved_models")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, osName := range []string{"windows", "linux"} {
		r := &Record{OS: osName, Target: "local", Checkout: checkout, Home: home}
		acts := Undo(r, UndoOptions{})
		if len(acts) != 3 {
			t.Fatalf("%s: %d actions", osName, len(acts))
		}
		if acts[0].Data || !strings.Contains(acts[0].Code, "status --porcelain") {
			t.Errorf("%s: the checkout is removed without checking for local work", osName)
		}
		if !acts[1].Data || len(acts[1].Items) != 1 || acts[1].Items[0] != filepath.Join(home, "saved_models") {
			t.Errorf("%s: data beside the checkout: %+v", osName, acts[1])
		}
		if acts[2].Data {
			t.Errorf("%s: removing the empty home is data", osName)
		}
	}
	if acts := Undo(&Record{OS: "windows", Target: "local", Checkout: `C:\Users\u`}, UndoOptions{}); len(acts) != 0 {
		t.Errorf("a protected checkout is removed: %+v", acts)
	}
}

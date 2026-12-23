package cli

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/InstallZero/installzero/internal/ui"
)

func TestChooseModelFromPastedKey(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("INSTALLZERO_STATE", dir)
	key := "xai-" + strings.Repeat("a", 40)
	in := bufio.NewReader(strings.NewReader("gsk_" + strings.Repeat("b", 40) + "\n" + key + "\n"))
	var out strings.Builder
	spec, pasted, how, err := chooseModel("", true, in, &out, ui.New(&out))
	if err != nil {
		t.Fatal(err)
	}
	if spec != "xai:grok-4.7" || pasted != key || how != "picked from the pasted API key" {
		t.Errorf("spec %q, pasted %q, how %q", spec, pasted, how)
	}
	for _, want := range []string{"That looks like a Groq key;", "That looks like an xAI key: Grok 4.7 (hosted, xAI)."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	saved, _ := os.ReadFile(filepath.Join(dir, "model-choice.txt"))
	if strings.TrimSpace(string(saved)) != "xai" {
		t.Errorf("saved choice %q: the vendor, never the key", saved)
	}
}

func TestChooseModelStillTakesNames(t *testing.T) {
	t.Setenv("INSTALLZERO_STATE", t.TempDir())
	var out strings.Builder
	spec, pasted, how, err := chooseModel("", true, bufio.NewReader(strings.NewReader("3\n")), &out, ui.New(&out))
	if err != nil || spec != "anthropic:claude-opus-5-5" || pasted != "" || how != "asked" {
		t.Errorf("3: %q %q %q %v", spec, pasted, how, err)
	}
}

func TestChooseModelSaysHow(t *testing.T) {
	t.Setenv("INSTALLZERO_STATE", t.TempDir())
	var out strings.Builder
	none := bufio.NewReader(strings.NewReader(""))
	if spec, _, how, _ := chooseModel("", false, none, &out, ui.New(&out)); spec != "" || !strings.HasPrefix(how, "not asked") {
		t.Errorf("no keyboard: %q %q", spec, how)
	}
	if spec, _, how, _ := chooseModel("google", false, none, &out, ui.New(&out)); spec != "google:gemini-4-argon" || how != "--model" {
		t.Errorf("--model: %q %q", spec, how)
	}
	if spec, _, how, _ := chooseModel("", false, none, &out, ui.New(&out)); spec != "google:gemini-4-argon" || how != "remembered from an earlier run" {
		t.Errorf("remembered: %q %q", spec, how)
	}
}

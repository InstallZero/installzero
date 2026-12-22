package llm

import "testing"

func TestKeyVendor(t *testing.T) {
	for key, want := range map[string][2]string{
		"sk-ant-api03-aaaaaaaaaaaaaaaaaaaaaaaa":   {"anthropic", "Anthropic"},
		"sk-proj-aaaaaaaaaaaaaaaaaaaaaaaaaaaa":    {"openai", "OpenAI"},
		"sk-svcacct-aaaaaaaaaaaaaaaaaaaaaaaaaa":   {"openai", "OpenAI"},
		"sk-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": {"openai", "OpenAI"},
		"xai-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":  {"xai", "xAI"},
		"AIzaSyaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": {"google", "Google"},
		"hf_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":  {"hf", "Hugging Face"},
		"sk-or-v1-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": {"", "OpenRouter"},
		"gsk_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": {"", "Groq"},
		"  xai-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa \n": {"xai", "xAI"},
		"anthropic":                             {"", ""},
		"sk-short":                              {"", ""},
		"openai:gpt-5.6-sol-aaaaaaaaaaaaaaaaaa": {"", ""},
		`C:\models\sk-aaaaaaaaaaaaaaaaaaaaa.gguf`: {"", ""},
		"https://sk-aaaaaaaaaaaaaaaaaaa.example":  {"", ""},
	} {
		p, v := KeyVendor(key)
		if p != want[0] || v != want[1] {
			t.Errorf("KeyVendor(%q) = %q, %q; want %q, %q", key, p, v, want[0], want[1])
		}
	}
}

func TestKeyMismatch(t *testing.T) {
	openai := "sk-proj-aaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if got := KeyMismatch("anthropic", openai); got != "That looks like an OpenAI key, not an Anthropic one." {
		t.Errorf("anthropic: %q", got)
	}
	if got := KeyMismatch("google", "xai-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); got != "That looks like an xAI key, not a Google one." {
		t.Errorf("google: %q", got)
	}
	if got := KeyMismatch("openai", openai); got != "" {
		t.Errorf("matching key: %q", got)
	}
	if got := KeyMismatch("anthropic", "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"); got != "" {
		t.Errorf("unknown prefix: %q", got)
	}
}

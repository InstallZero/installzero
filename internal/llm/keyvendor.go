package llm

import "strings"

// keyPrefixes tell API keys apart by vendor, most specific first. Provider
// is "" for vendors installzero does not use. A bare "sk-" is a guess
// (OpenAI's older keys; other vendors use it too): the provider's own check
// of the key decides.
var keyPrefixes = []struct{ prefix, provider, vendor string }{
	{"sk-ant-", "anthropic", "Anthropic"},
	{"sk-or-", "", "OpenRouter"},
	{"sk-proj-", "openai", "OpenAI"},
	{"sk-svcacct-", "openai", "OpenAI"},
	{"sk-admin-", "openai", "OpenAI"},
	{"xai-", "xai", "xAI"},
	{"AIza", "google", "Google"},
	{"hf_", "hf", "Hugging Face"},
	{"gsk_", "", "Groq"},
	{"pplx-", "", "Perplexity"},
	{"sk-", "openai", "OpenAI"},
}

// KeyVendor is the provider and vendor a pasted API key looks like it
// belongs to, from its prefix; both are "" when s does not look like a key.
func KeyVendor(s string) (provider, vendor string) {
	s = strings.TrimSpace(s)
	if len(s) < 20 || strings.ContainsAny(s, " \t:/\\") {
		return "", ""
	}
	for _, p := range keyPrefixes {
		if strings.HasPrefix(s, p.prefix) {
			return p.provider, p.vendor
		}
	}
	return "", ""
}

// VendorName is the vendor behind a provider, as people call it.
func VendorName(provider string) string {
	for _, p := range keyPrefixes {
		if p.provider == provider {
			return p.vendor
		}
	}
	return provider
}

// AVendor is "an OpenAI", "a Google": the vendor with its article.
func AVendor(vendor string) string {
	switch vendor {
	case "Anthropic", "OpenAI", "OpenRouter", "xAI":
		return "an " + vendor
	}
	return "a " + vendor
}

// KeyMismatch is why key cannot be provider's ("That looks like an OpenAI
// key, not an Anthropic one."), or "" when its prefix fits or tells nothing.
func KeyMismatch(provider, key string) string {
	p, v := KeyVendor(key)
	if v == "" || p == provider {
		return ""
	}
	return "That looks like " + AVendor(v) + " key, not " + AVendor(VendorName(provider)) + " one."
}

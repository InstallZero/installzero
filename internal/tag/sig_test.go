package tag

import (
	"strings"
	"testing"
)

func TestTagCert(t *testing.T) {
	for _, p := range []string{"o/r", "https://example.com/" + strings.Repeat("é/x", 100) + "@v1"} {
		c, err := tagCert(p)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := tagIn(c); !ok || got != p {
			t.Fatalf("tagIn = %q %v, want %q", got, ok, p)
		}
	}
}

package email_tracking

import (
	"strings"
	"testing"
)

func TestInjectTrackingRewritesLinksAndAddsPixel(t *testing.T) {
	input := `<!DOCTYPE html><html><body><a href="https://example.com/page">Go</a><a href="mailto:test@example.com">Mail</a><a href="https://api.test/unsubscribe?x=1">Unsub</a></body></html>`

	out, links, err := InjectTracking(input, "token-123", "https://api.test", Options{
		ExcludePrefixes: []string{"mailto:"},
		ExcludeContains: []string{"/unsubscribe"},
	})
	if err != nil {
		t.Fatalf("InjectTracking returned error: %v", err)
	}

	if len(links) != 1 {
		t.Fatalf("expected 1 tracked link, got %d", len(links))
	}
	if links[0].LinkID != 1 || links[0].URL != "https://example.com/page" {
		t.Fatalf("unexpected tracked link payload: %+v", links[0])
	}
	if !strings.Contains(out, `href="https://api.test/p/c/token-123/1"`) {
		t.Fatalf("expected rewritten click url, got %s", out)
	}
	if !strings.Contains(out, `href="mailto:test@example.com"`) {
		t.Fatalf("expected mailto link to stay intact, got %s", out)
	}
	if !strings.Contains(out, `href="https://api.test/unsubscribe?x=1"`) {
		t.Fatalf("expected unsubscribe link to stay intact, got %s", out)
	}
	if !strings.Contains(out, `src="https://api.test/p/o/token-123"`) {
		t.Fatalf("expected open pixel to be injected, got %s", out)
	}
}

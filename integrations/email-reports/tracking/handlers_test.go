package tracking

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestClickRedirectHandler_MissingLinkRedirectsToWeb(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("APP_URL_WEB", "http://localhost:3000")

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/p/c/not-a-uuid/1", nil)
	c.Params = gin.Params{
		{Key: "token", Value: "not-a-uuid"},
		{Key: "linkId", Value: "1"},
	}

	ClickRedirectHandler(c)

	if w.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", w.Code)
	}
	if got := w.Header().Get("Location"); got != "http://localhost:3000?email_link=unavailable" {
		t.Fatalf("unexpected redirect location: %q", got)
	}
}

func TestClickRedirectHandler_MissingLinkRendersFallbackPage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("APP_URL_WEB", "")

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/p/c/not-a-uuid/1", nil)
	c.Params = gin.Params{
		{Key: "token", Value: "not-a-uuid"},
		{Key: "linkId", Value: "1"},
	}

	ClickRedirectHandler(c)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Link unavailable") || !strings.Contains(body, "This link is no longer available") {
		t.Fatalf("expected fallback HTML, got: %q", body)
	}
}

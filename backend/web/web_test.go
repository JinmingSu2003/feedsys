package web

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestEmbeddedFrontend(t *testing.T) {
	router := gin.New()
	Register(router)
	get := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Fatalf("GET %s returned %d and %d bytes", path, w.Code, w.Body.Len())
		}
		return w.Body.String()
	}
	page := get("/")
	assets := regexp.MustCompile(`(?:src|href)="(/ui/[^"]+)"`).FindAllStringSubmatch(page, -1)
	if len(assets) == 0 {
		t.Fatal("missing frontend bundle in index.html")
	}
	for _, asset := range assets {
		get(asset[1])
	}
	get("/ui-assets/cover.png")
}

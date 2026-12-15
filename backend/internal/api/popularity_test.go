package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"feedsys/internal/follow"

	"github.com/gin-gonic/gin"
)

func TestPopularityRouteValidation(t *testing.T) {
	r := gin.New()
	RegisterFeedRoutes(r, nil, nil, follow.FeedPolicy{Mode: follow.ModeHybrid})
	for _, test := range []struct {
		body, auth string
		status     int
	}{
		{"{", "", http.StatusBadRequest},
		{`{"offset":-1}`, "", http.StatusBadRequest},
		{`{"limit":"ten"}`, "", http.StatusBadRequest},
		{"{}", "invalid", http.StatusUnauthorized},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/feed/popularity", strings.NewReader(test.body))
		req.Header.Set("Authorization", test.auth)
		r.ServeHTTP(rec, req)
		if rec.Code != test.status {
			t.Errorf("body %s: got %d, want %d", test.body, rec.Code, test.status)
		}
	}
}

package api

import (
	"encoding/json"
	"feedsys/internal/account"
	"feedsys/internal/follow"
	"feedsys/internal/video"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestPublicAuthorProfile(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&account.Account{}, &follow.Fan{}, &follow.Follow{}, &video.Video{}); err != nil {
		t.Fatal(err)
	}
	works := []video.Video{{AuthorID: 2, LikeCounts: 100}}
	for range 201 {
		works = append(works, video.Video{AuthorID: 1, LikeCounts: 2})
	}
	for _, row := range []any{
		&account.Account{ID: 1, Username: "影流", Password: "secret", Token: "secret", RefreshToken: "secret", Bio: "简介"},
		&account.Account{ID: 3, Username: "新用户"},
		&follow.Fan{UserID: 1, FanID: 2}, &follow.Follow{UserID: 1, TargetID: 3}, &works,
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}

	router := gin.New()
	RegisterAccountRoutes(router, db, nil)
	get := func(path string, status int) profileResponse {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/account/profile"+path, nil))
		if w.Code != status || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("profile %s returned %d or exposed credentials", path, w.Code)
		}
		var profile profileResponse
		if err := json.Unmarshal(w.Body.Bytes(), &profile); err != nil {
			t.Fatal(err)
		}
		return profile
	}
	get("", http.StatusUnauthorized)
	get("/0", http.StatusBadRequest)
	get("/invalid", http.StatusBadRequest)
	get("/999", http.StatusNotFound)
	p := get("/1", http.StatusOK)
	if p.Account.ID != 1 || p.Account.Bio != "简介" || p.FollowerCount != 1 || p.FollowingCount != 1 ||
		p.TotalLikes != 402 || p.VideoCount != 201 || len(p.Videos) != 200 {
		t.Fatalf("wrong profile data: author=%d likes=%d works=%d returned=%d", p.Account.ID, p.TotalLikes, p.VideoCount, len(p.Videos))
	}
	for _, v := range p.Videos {
		if v.AuthorID != 1 {
			t.Fatal("included a different author's work")
		}
	}
	if empty := get("/3", http.StatusOK); empty.Videos == nil || len(empty.Videos) != 0 || empty.TotalLikes != 0 {
		t.Fatal("expected an empty work list")
	}
}

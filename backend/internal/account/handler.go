package account

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	apierror "feedsys/internal/errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

type AccountHandler struct {
	accountservice *AccountService
}

func NewAccountHandler(accountservice *AccountService) *AccountHandler {
	return &AccountHandler{accountservice: accountservice}
}

func (h *AccountHandler) CreateAccount(c *gin.Context) {
	var req CreateAccountRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if err := h.accountservice.CreateAccount(c.Request.Context(), &Account{
		Username: req.Username,
		Password: req.Password,
	}); err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "account created"})
}

func (h *AccountHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	accessToken, refershToken, err := h.accountservice.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	acc, err := h.accountservice.FindByUsername(c.Request.Context(), req.Username)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(200, LoginResponse{
		Token:        accessToken,
		RefreshToken: refershToken,
		Username:     req.Username,
		AccountID:    acc.ID,
	})
}

func (h *AccountHandler) Logout(c *gin.Context) {
	accountID, err := getAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	if err := h.accountservice.Logout(c.Request.Context(), accountID); err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(200, gin.H{"message": "account logged out"})
}

func (h *AccountHandler) Refresh(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	newToken, accountID, username, err := h.accountservice.RefreshAccessToken(c.Request.Context(), req.RefreshToken)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	c.JSON(http.StatusOK, LoginResponse{Token: newToken, AccountID: accountID, Username: username})
}

func randHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("rand.Read: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func buildAbsoluteURL(c *gin.Context, p string) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if xf := c.GetHeader("X-Forwarded-Proto"); xf != "" {
		scheme = xf
	}
	return fmt.Sprintf("%s://%s%s", scheme, c.Request.Host, p)
}

func getAccountID(c *gin.Context) (uint, error) {
	value, exists := c.Get("accountID")
	if !exists {
		return 0, apierror.ErrUnauthorized
	}
	id, ok := value.(uint)
	if !ok {
		return 0, errors.New("accountID has invalid type")
	}
	return id, nil
}

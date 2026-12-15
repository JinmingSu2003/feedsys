package video

import (
	"context"
	"crypto/md5"
	"encoding/json"
	apierror "feedsys/internal/errors"
	"feedsys/internal/infra/redis"
	"feedsys/internal/middleware/jwt"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
)

const sessionTTL = 24 * time.Hour
const FileMaxSize = 200 << 20

type ChunkUploadHandler struct {
	cache *redis.Client
}

func NewChunkUploadHandler(cache *redis.Client) *ChunkUploadHandler {
	return &ChunkUploadHandler{cache: cache}
}

func (h *ChunkUploadHandler) sessionKey(uploadID string) string {
	return h.cache.Key("chunk_upload:%s", uploadID)
}

func (h *ChunkUploadHandler) hashKey(accountID uint, filehash string) string {
	return h.cache.Key("chunk_hash_upload:%d:%s", accountID, filehash)
}

func (h *ChunkUploadHandler) getSession(c *gin.Context, uploadID string) (*ChunkUploadSession, error) {
	if h.cache == nil {
		return nil, apierror.ErrUploadUnavailable
	}
	b, err := h.cache.GetBytes(c.Request.Context(), h.sessionKey(uploadID))
	if redis.IsMiss(err) {
		return nil, apierror.ErrUploadNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", apierror.ErrUploadUnavailable, err)
	}
	var session ChunkUploadSession
	if err := json.Unmarshal(b, &session); err != nil {
		return nil, err
	}
	return &session, nil
}

func (h *ChunkUploadHandler) saveSession(c *gin.Context, session *ChunkUploadSession) error {
	if h.cache == nil {
		return apierror.ErrUploadUnavailable
	}
	b, err := json.Marshal(session)
	if err != nil {
		return err
	}
	if err := h.cache.SetBytes(c.Request.Context(), h.sessionKey(session.UploadID), b, sessionTTL); err != nil {
		return fmt.Errorf("%w: %w", apierror.ErrUploadUnavailable, err)
	}
	return nil
}

func (h *ChunkUploadHandler) InitChunkUpload(c *gin.Context) {
	if h.cache == nil {
		apierror.Write(c, apierror.ErrUploadUnavailable)
		return
	}
	var req InitChunkUploadRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}
	if req.FileSize > FileMaxSize {
		apierror.Write(c, apierror.ErrFileTooLarge)
		return
	}
	id, err := jwt.GetAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	//当前session继续上传
	hashkey := h.hashKey(id, req.FileHash)
	existingID, err := h.cache.GetBytes(c.Request.Context(), hashkey)
	if err != nil && len(existingID) != 0 {
		session, sessionerr := h.getSession(c, string(existingID))
		if sessionerr == nil {
			_ = h.cache.SetBytes(c.Request.Context(), hashkey, existingID, sessionTTL)
			_ = h.saveSession(c, session)
			c.JSON(http.StatusOK, gin.H{
				"upload_id":       session.UploadID,
				"uploaded_chunks": session.UploadedChunks(),
			})
			return
		}
	}
	//创建新的session
	upid, _ := randHex(16)
	uploadID := upid + fmt.Sprintf("%d", time.Now().UnixNano())
	session := &ChunkUploadSession{
		UploadID:     uploadID,
		AccountID:    id,
		Filename:     req.Filename,
		FileSize:     req.FileSize,
		ChunkSize:    req.ChunkSize,
		TotalChunks:  req.TotalChunks,
		FileHash:     req.FileHash,
		UploadedBits: make([]bool, req.TotalChunks),
	}
	if err := h.saveSession(c, session); err != nil {
		apierror.Write(c, err)
		return
	}

	if err := h.cache.SetBytes(c.Request.Context(), hashkey, []byte(uploadID), sessionTTL); err != nil {
		apierror.Write(c, fmt.Errorf("%w: %w", apierror.ErrUploadUnavailable, err))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"upload_id":       uploadID,
		"uploaded_chunks": []int{},
	})

}

func (h *ChunkUploadHandler) UploadChunk(c *gin.Context) {
	if h.cache == nil {
		apierror.Write(c, apierror.ErrUploadUnavailable)
		return
	}
	var req UploadChunkRequest
	if err := c.ShouldBind(&req); err != nil {
		apierror.Write(c, apierror.ErrValidation)
		return
	}
	session, err := h.getSession(c, req.UploadID)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	accountID, err := jwt.GetAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	if session.AccountID != accountID {
		apierror.Write(c, apierror.ErrUploadForbidden)
		return
	}
	if req.ChunkIndex < 0 || req.ChunkIndex >= session.TotalChunks {
		apierror.Write(c, apierror.InvalidArgument("chunk_index 超出本次上传的分片范围。"))
		return
	}

	if session.UploadedBits[req.ChunkIndex] {
		c.JSON(http.StatusOK, gin.H{"chunk_index": req.ChunkIndex})
		return
	}

	f, err := c.FormFile("file")
	if err != nil {
		apierror.Write(c, apierror.InvalidArgument("缺少 file 分片文件。"))
		return
	}
	chunkFile, err := f.Open()
	if err != nil {
		apierror.Write(c, err)
		return
	}
	defer chunkFile.Close()

	hash := md5.New()
	if _, err := io.Copy(hash, chunkFile); err != nil {
		apierror.Write(c, err)
		return
	}
	actualHash := fmt.Sprintf("%x", hash.Sum(nil))
	if actualHash != req.ChunkHash {
		apierror.WriteDetails(c, apierror.ErrChunkHash, gin.H{"expected": req.ChunkHash, "actual": actualHash})
		return
	}
	tmpDir := filepath.Join(".run", "uploads", "tmp", req.UploadID)
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		apierror.Write(c, err)
		return
	}

	chunkPath := filepath.Join(tmpDir, fmt.Sprintf("%d", req.ChunkIndex))
	if _, seekErr := chunkFile.Seek(0, io.SeekStart); seekErr != nil {
		apierror.Write(c, seekErr)
		return
	}

	dst, err := os.Create(chunkPath)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, chunkFile); err != nil {
		apierror.Write(c, err)
		return
	}

	session.UploadedBits[req.ChunkIndex] = true

	if err := h.saveSession(c, session); err != nil {
		apierror.Write(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"chunk_index": req.ChunkIndex})

}

func (h *ChunkUploadHandler) ChunkStatus(c *gin.Context) {
	if h.cache == nil {
		apierror.Write(c, apierror.ErrUploadUnavailable)
		return
	}

	var req ChunkStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}

	session, err := h.getSession(c, req.UploadID)
	if err != nil {
		apierror.Write(c, err)
		return
	}

	accountID, err := jwt.GetAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	if session.AccountID != accountID {
		apierror.Write(c, apierror.ErrUploadForbidden)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"upload_id":       session.UploadID,
		"uploaded_chunks": session.UploadedChunks(),
		"total_chunks":    session.TotalChunks,
	})
}
func (h *ChunkUploadHandler) CompleteChunkUpload(c *gin.Context) {
	if h.cache == nil {
		apierror.Write(c, apierror.ErrUploadUnavailable)
		return
	}

	var req CompleteChunkUploadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Write(c, apierror.InvalidBody(err))
		return
	}

	session, err := h.getSession(c, req.UploadID)
	if err != nil {
		apierror.Write(c, err)
		return
	}

	accountID, err := jwt.GetAccountID(c)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	if session.AccountID != accountID {
		apierror.Write(c, apierror.ErrUploadForbidden)
		return
	}

	if !session.IsComplete() {
		missing := 0
		for _, uploaded := range session.UploadedBits {
			if !uploaded {
				missing++
				if missing > 5 {
					missing = 5
					break
				}
			}
		}
		apierror.WriteDetails(c, apierror.ErrUploadIncomplete, gin.H{
			"missing":   missing,
			"completed": len(session.UploadedChunks()),
			"total":     session.TotalChunks,
		})
		return
	}

	date := time.Now().Format("20060102")
	relDir := filepath.Join("videos", fmt.Sprintf("%d", accountID), date)
	root := filepath.Join(".run", "uploads")
	absDir := filepath.Join(root, relDir)
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		apierror.Write(c, err)
		return
	}

	filename, err := randHex(16)
	if err != nil {
		apierror.Write(c, err)
		return
	}
	tmpDir := filepath.Join(".run", "uploads", "tmp", req.UploadID)
	if err := saveUpload(c.Request.Context(), tmpDir, session.TotalChunks, filepath.Join(absDir, filename)); err != nil {
		apierror.Write(c, err)
		return
	}

	// Clean up temp chunks
	_ = os.RemoveAll(tmpDir)

	// Clean up Redis session
	_ = h.cache.Del(c.Request.Context(), h.sessionKey(req.UploadID))
	_ = h.cache.Del(c.Request.Context(), h.hashKey(accountID, session.FileHash))

	urlPath := fmt.Sprintf("/static/videos/%d/%s/%s", accountID, date, filename)
	playURL := buildAbsoluteURL(c, urlPath+".mp4")

	c.JSON(http.StatusOK, gin.H{
		"url":       playURL,
		"play_url":  playURL,
		"cover_url": buildAbsoluteURL(c, urlPath+".jpg"),
	})
}

// Leave the chunks and upload session available for retry until both files exist.
func saveUpload(ctx context.Context, tmpDir string, total int, base string) (err error) {
	videoPath := base + ".mp4"
	file, err := os.OpenFile(videoPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(videoPath)
		}
	}()
	for i := 0; i < total; i++ {
		chunk, err := os.Open(filepath.Join(tmpDir, fmt.Sprint(i)))
		if err != nil {
			file.Close()
			return err
		}
		_, err = io.Copy(file, chunk)
		chunk.Close()
		if err != nil {
			file.Close()
			return err
		}
	}
	if err := file.Close(); err != nil {
		return err
	}
	return CreateCover(ctx, videoPath)
}

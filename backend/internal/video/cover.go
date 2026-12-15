package video

import (
	"bytes"
	"context"
	"errors"
	apierror "feedsys/internal/errors"
	"fmt"
	"image/jpeg"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Each upload runs two external processes in sequence. Bound concurrent decoders.
var coverSlots = make(chan struct{}, 2)

// CreateCover saves the midpoint next to an uploaded MP4 without replacing an existing image.
func CreateCover(ctx context.Context, videoPath string) error {
	coverPath := strings.TrimSuffix(videoPath, ".mp4") + ".jpg"
	if _, err := os.Lstat(coverPath); err == nil {
		return os.ErrExist
	} else if !os.IsNotExist(err) {
		return err
	}
	frame, err := midpointJPEG(ctx, videoPath)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(coverPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(frame)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(coverPath)
	}
	return err
}

func midpointJPEG(ctx context.Context, videoPath string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	select {
	case coverSlots <- struct{}{}:
		defer func() { <-coverSlots }()
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %w", apierror.ErrUploadUnavailable, ctx.Err())
	}

	// Only read the local MP4. Use the video track's duration, excluding cover art.
	durationText, err := exec.CommandContext(ctx, "ffprobe",
		"-v", "error", "-protocol_whitelist", "file", "-f", "mov",
		"-select_streams", "V:0", "-show_entries", "stream=duration",
		"-of", "default=noprint_wrappers=1:nokey=1", videoPath).Output()
	if err != nil {
		return nil, coverError(ctx, err)
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(string(durationText)), 64)
	if err != nil || duration <= 0 || math.IsInf(duration, 0) || math.IsNaN(duration) {
		return nil, apierror.InvalidArgument("请上传包含有效视频画面的 MP4 文件。")
	}

	middle := strconv.FormatFloat(duration/2, 'f', 6, 64)
	frame, err := exec.CommandContext(ctx, "ffmpeg",
		"-nostdin", "-v", "error", "-protocol_whitelist", "file", "-f", "mov",
		"-threads", "2", "-ss", middle, "-i", videoPath, "-map", "0:V:0",
		"-frames:v", "1", "-vf", "scale='min(640,iw)':'min(640,ih)':force_original_aspect_ratio=decrease",
		"-c:v", "mjpeg", "-threads", "1", "-q:v", "3", "-f", "image2pipe", "pipe:1").Output()
	if err != nil {
		return nil, coverError(ctx, err)
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(frame)); err != nil {
		return nil, apierror.InvalidArgument("无法截取视频中间帧，请检查视频文件。")
	}
	return frame, nil
}

func coverError(ctx context.Context, err error) error {
	var exitErr *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exitErr) {
		return fmt.Errorf("%w: generate cover: %w", apierror.ErrUploadUnavailable, err)
	}
	return fmt.Errorf("%w: %w", apierror.InvalidArgument("无法生成封面，请检查 MP4 文件是否可播放。"), err)
}

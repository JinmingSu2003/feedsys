// Command covers creates missing JPEGs for videos uploaded before automatic covers.
package main

import (
	"context"
	"errors"
	"feedsys/internal/video"
	"log"
	"os"
	"path/filepath"
)

func main() {
	files, err := filepath.Glob(".run/uploads/videos/*/*/*.mp4")
	if err != nil {
		log.Fatal(err)
	}
	var created, skipped, failed int
	for _, path := range files {
		err := video.CreateCover(context.Background(), path)
		switch {
		case err == nil:
			created++
		case errors.Is(err, os.ErrExist):
			skipped++
		default:
			log.Printf("%s: %v", path, err)
			failed++
		}
	}
	log.Printf("封面生成完成，新增 %d，已有 %d，失败 %d", created, skipped, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

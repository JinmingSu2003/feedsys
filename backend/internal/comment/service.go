package comment

import (
	"context"
	"errors"
	apierror "feedsys/internal/errors"
	"feedsys/internal/infra/mq"
	"feedsys/internal/video"
	"strings"

	"gorm.io/gorm"
)

type CommentService struct {
	repo            *CommentRepository
	VideoRepository *video.VideoRepository
	commentMQ       *mq.CommentMQ
}

func NewCommentService(repo *CommentRepository, videoRepo *video.VideoRepository,
	commentMQ *mq.CommentMQ) *CommentService {
	return &CommentService{repo: repo, VideoRepository: videoRepo, commentMQ: commentMQ}
}

func (s *CommentService) Publish(ctx context.Context, comment *Comment) error {
	return s.publish(ctx, comment, true)
}

func (s *CommentService) PublishNow(ctx context.Context, comment *Comment) error {
	return s.publish(ctx, comment, false)
}

func (s *CommentService) publish(ctx context.Context, comment *Comment, useQueue bool) error {
	if comment == nil {
		return apierror.InvalidArgument("请提供评论信息。")
	}
	comment.Username = strings.TrimSpace(comment.Username)
	comment.Content = strings.TrimSpace(comment.Content)
	if comment.VideoID == 0 || comment.AuthorID == 0 {
		return apierror.InvalidArgument("video_id 和 author_id 必须大于 0。")
	}
	if comment.Content == "" {
		return apierror.InvalidArgument("评论内容不能为空。")
	}
	exists, err := s.VideoRepository.IsExist(ctx, comment.VideoID)
	if err != nil {
		return err
	}
	if !exists {
		return apierror.ErrVideoNotFound
	}
	if useQueue && s.commentMQ != nil {
		if err := s.commentMQ.Publish(ctx, comment.ParentID, comment.TopParentID, comment.Username, comment.VideoID, comment.AuthorID, comment.Content); err == nil {
			return nil
		}
	}
	err = s.repo.CreateComment(ctx, comment)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apierror.ErrParentNotFound
	}
	return err
}

func (s *CommentService) Delete(ctx context.Context, comment_id uint, author_id uint) error {
	if comment_id == 0 || author_id == 0 {
		return apierror.InvalidArgument("comment_id 和 author_id 必须大于 0。")
	}
	comment, err := s.repo.GetByID(ctx, comment_id)
	if err != nil {
		return err
	}
	if comment == nil {
		return apierror.ErrCommentNotFound
	}

	if comment.AuthorID != author_id {
		return apierror.ErrDeleteComment
	}
	needsql := true
	if s.commentMQ != nil {
		if err := s.commentMQ.Delete(ctx, comment.ID); err == nil {
			needsql = false
		}
	}
	if needsql {
		if err := s.repo.DeleteComment(ctx, comment); err != nil {
			return err
		}
	}
	return nil
}

func (s *CommentService) GetAllComments(ctx context.Context, videoID uint) ([]Comment, error) {
	isexist, err := s.VideoRepository.IsExist(ctx, videoID)
	if err != nil {
		return []Comment{}, err
	}
	if !isexist {
		return []Comment{}, apierror.ErrVideoNotFound
	}
	comments, err := s.repo.GetAllComments(ctx, videoID)
	if err != nil {
		return []Comment{}, err
	}
	return comments, nil
}

func (s *CommentService) GetTopParent(ctx context.Context, id, videoID uint) (uint, error) {
	pid, err := s.repo.GetTopParent(ctx, id, videoID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, apierror.ErrParentNotFound
	}
	if err != nil {
		return 0, err
	}
	return pid, nil
}

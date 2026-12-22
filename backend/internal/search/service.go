package search

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	apierror "feedsys/internal/errors"
	"feedsys/internal/feed"
	"feedsys/internal/video"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/elastic/go-elasticsearch/v9"
	essearch "github.com/elastic/go-elasticsearch/v9/typedapi/core/search"
	"github.com/elastic/go-elasticsearch/v9/typedapi/types"
	"github.com/elastic/go-elasticsearch/v9/typedapi/types/enums/operator"
	"github.com/elastic/go-elasticsearch/v9/typedapi/types/enums/refresh"
	"github.com/elastic/go-elasticsearch/v9/typedapi/types/enums/result"
	"github.com/elastic/go-elasticsearch/v9/typedapi/types/enums/textquerytype"
)

const (
	VideoIndex = "videos"
)

//go:embed mapping.json
var videoMapping []byte

type SearchService struct {
	client *elasticsearch.TypedClient
	fs     *feed.FeedService
}

func NewSearchService(client *elasticsearch.TypedClient, fs *feed.FeedService) *SearchService {
	return &SearchService{client: client, fs: fs}
}

func (ss *SearchService) Ensure_Index(ctx context.Context) error {
	exist, err := ss.client.Indices.Exists(VideoIndex).Do(ctx)
	if err != nil {
		return err
	}
	if exist {
		return nil
	}
	reader := bytes.NewReader(videoMapping)
	resp, err := ss.client.Indices.Create(VideoIndex).Raw(reader).Do(ctx)
	if err != nil {
		return err
	}
	if !resp.Acknowledged {
		return errors.New("video index creation not acknowledged")
	}
	return nil
}

func (ss *SearchService) Add_Index(ctx context.Context, video *video.Video) error {
	if video == nil {
		return errors.New("no video")
	}
	id := video.ID
	if id <= 0 {
		return errors.New("no video id")
	}
	doc := videoDocument{
		ID:          id,
		Title:       video.Title,
		Description: video.Description,
		AISummary:   video.AiSummary,
		Username:    video.Username,
		CreateTime:  video.CreateTime.UnixMilli(),
	}
	_, err := ss.client.Index(VideoIndex).Id(strconv.FormatUint(uint64(id), 10)).
		Document(doc).Refresh(refresh.Waitfor).Do(ctx)
	if err != nil {
		return err
	}
	return nil
}

func (ss *SearchService) Delete_Index(ctx context.Context, id uint) error {
	if id <= 0 || uint(id) == math.MaxUint64 {
		return apierror.InvalidArgument("请提供有效的视频 ID。")
	}
	resp, err := ss.client.Delete(VideoIndex, strconv.FormatUint(uint64(id), 10)).
		Refresh(refresh.Waitfor).
		Do(ctx)
	if err != nil {
		return fmt.Errorf("delete video %d from index: %w", id, err)
	}
	if resp.Result != result.Deleted && resp.Result != result.Notfound {
		return fmt.Errorf("delete video %d: unexpected result %q from index %s", id, resp.Result, VideoIndex)
	}
	return nil
}

func (ss *SearchService) Search_Videos(ctx context.Context, req *SearchRequest) (*SearchResult, error) {
	keyword := strings.TrimSpace(req.Keyword)
	if keyword == "" {
		return nil, apierror.InvalidArgument("搜索关键词不能为空。")
	}
	if req.Limit == 0 {
		req.Limit = 10
	}
	if req.Limit < 1 || req.Limit > 50 {
		return nil, apierror.InvalidArgument("每页视频数量应在 1 到 50 之间。")
	}
	body := &essearch.Request{
		Query: &types.Query{
			MultiMatch: &types.MultiMatchQuery{
				Query:    keyword,
				Type:     &textquerytype.Crossfields,
				Operator: &operator.And,
				Fields:   []string{"title^3", "description^2", "aisummary", "username^2", "username.keyword^4"},
			},
		},
		Sort: []types.SortCombinations{
			map[string]string{"_score": "desc"},
			map[string]string{"create_time": "desc"},
			map[string]string{"id": "desc"},
		},
		Source_:        false,
		TrackTotalHits: false,
	}
	if c := req.Cursor; c != nil {
		if c.Score < 0 || math.IsNaN(c.Score) || math.IsInf(c.Score, 0) {
			return nil, apierror.InvalidArgument("搜索游标无效。")
		}
		body.SearchAfter = []types.FieldValue{c.Score, c.CreateTime, c.ID}
	}
	resp, err := ss.client.Search().Index(VideoIndex).Request(body).
		Size(req.Limit + 1).AllowPartialSearchResults(false).Do(ctx)
	if err != nil {
		return nil, fmt.Errorf("search videos: %w", err)
	}
	if resp.TimedOut || resp.Shards_.Failed > 0 {
		return nil, errors.New("incomplete Elasticsearch video search")
	}
	hits := resp.Hits.Hits
	page := &SearchPage{
		VideoIDs: make([]uint, 0, req.Limit),
		HasMore:  len(hits) > req.Limit,
	}
	if page.HasMore {
		hits = hits[:req.Limit]
	}
	for _, hit := range hits {
		if hit.Id_ == nil {
			return nil, errors.New("video search hit missing _id")
		}
		id, err := strconv.ParseUint(*hit.Id_, 10, strconv.IntSize)
		if err != nil || uint(id) == math.MaxUint64 {
			return nil, fmt.Errorf("invalid video search _id %q", *hit.Id_)
		}
		page.VideoIDs = append(page.VideoIDs, uint(id))
	}
	if page.HasMore {
		last := hits[len(hits)-1]
		if len(last.Sort) != 3 {
			return nil, errors.New("video search hit missing sort values")
		}
		score, scoreOK := last.Sort[0].(float64)
		millis, timeOK := last.Sort[1].(float64)
		if !scoreOK || !timeOK {
			return nil, errors.New("invalid video search sort values")
		}
		page.NextCursor = &SearchCursor{Score: score, CreateTime: int64(millis), ID: page.VideoIDs[len(hits)-1]}
	}
	return ss._page_to_video(ctx, page)

}

func (ss *SearchService) _page_to_video(ctx context.Context, page *SearchPage) (*SearchResult, error) {
	if page == nil {
		return &SearchResult{}, errors.New("search page is nil")
	}

	res := SearchResult{
		Videos:     make([]*video.Video, 0),
		HasMore:    page.HasMore,
		NextCursor: page.NextCursor,
	}

	if len(page.VideoIDs) == 0 {
		return &res, nil
	}

	videos, err := ss.fs.GetVideoByIDs(ctx, page.VideoIDs)
	if err != nil {
		return &SearchResult{}, err
	}

	res.Videos = videos
	return &res, nil
}

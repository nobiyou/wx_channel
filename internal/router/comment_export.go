package router

import (
	"context"
	"errors"
	"wx_channel/internal/api"
)

// ExportFeedComments reuses the same service and serialized queue as HTTP.
func (r *APIRouter) ExportFeedComments(ctx context.Context, request api.ExportFeedCommentsRequest) (*api.ExportFeedCommentsResult, error) {
	if r == nil || r.searchService == nil {
		return nil, errors.New("comment export service unavailable")
	}
	return r.searchService.ExportFeedCommentsToFile(ctx, request)
}

package service

import (
	"context"
	"errors"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// ActivityDeps is what an ActivityService needs.
type ActivityDeps struct {
	Store    model.ActivityStore
	Projects model.ProjectReader
	Cursor   *cursor.Codec
}

// ActivityService implements model.ActivityService, the business logic of the
// activity feed. It is safe for concurrent use.
type ActivityService struct {
	store    model.ActivityStore
	projects model.ProjectReader
	cursor   *cursor.Codec
}

var _ model.ActivityService = (*ActivityService)(nil)

// NewActivityService returns an ActivityService.
func NewActivityService(d ActivityDeps) (*ActivityService, error) {
	switch {
	case d.Store == nil:
		return nil, errors.New("new activity service: no Store")
	case d.Projects == nil:
		return nil, errors.New("new activity service: no Projects")
	case d.Cursor == nil:
		return nil, errors.New("new activity service: no Cursor")
	}
	return &ActivityService{store: d.Store, projects: d.Projects, cursor: d.Cursor}, nil
}

// ListActivity implements model.ActivityService.
func (s *ActivityService) ListActivity(ctx context.Context, userID, projectID string, page model.PageRequest) (model.Page[model.Event], error) {
	var none model.Page[model.Event]
	filter := model.CursorFilter{Endpoint: model.EndpointActivity, ParentID: projectID}
	var after *model.ActivityKey
	if page.Cursor != "" {
		after = &model.ActivityKey{}
		if err := s.cursor.Decode(page.Cursor, model.SortActivity, filter, &after.Seq); err != nil {
			return none, err
		}
	}
	// It is not found for a non-member and for a trashed project.
	if _, err := s.projects.Project(ctx, projectID, userID); err != nil {
		return none, storeError("get project", projectNotFound, err)
	}
	rows, err := s.store.ListActivity(ctx, projectID, after, page.Limit)
	if err != nil {
		return none, storeError("list activity", projectNotFound, err)
	}
	rows, next, err := cutPage(s.cursor, rows, page.Limit, model.SortActivity, filter, func(e model.Event) []any {
		return []any{e.Seq}
	})
	if err != nil {
		return none, err
	}
	return model.Page[model.Event]{Items: append([]model.Event{}, rows...), NextCursor: next}, nil
}

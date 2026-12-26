package service

import (
	"context"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

type activityStoreFake struct {
	rows  []model.Event // newest first
	after *model.ActivityKey
}

func (s *activityStoreFake) ListActivity(_ context.Context, _ string, after *model.ActivityKey, limit int) ([]model.Event, error) {
	s.after = after
	var out []model.Event
	for _, e := range s.rows {
		if (after == nil || e.Seq < after.Seq) && len(out) <= limit {
			out = append(out, e)
		}
	}
	return out, nil
}

type projectReaderFake struct{ err error }

func (p projectReaderFake) Project(context.Context, string, string) (model.ProjectView, error) {
	return model.ProjectView{}, p.err
}

func TestListActivity(t *testing.T) {
	codec, err := cursor.New([]config.CursorKey{{Version: "v1", Key: make([]byte, 32)}})
	if err != nil {
		t.Fatal(err)
	}
	store := &activityStoreFake{rows: []model.Event{{Seq: 3}, {Seq: 2}, {Seq: 1}}}
	svc, err := NewActivityService(ActivityDeps{Store: store, Projects: projectReaderFake{}, Cursor: codec})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	first, err := svc.ListActivity(ctx, "u", "p", model.PageRequest{Limit: 2})
	if err != nil || len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("first page = %+v, %v", first, err)
	}
	second, err := svc.ListActivity(ctx, "u", "p", model.PageRequest{Limit: 2, Cursor: *first.NextCursor})
	if err != nil || len(second.Items) != 1 || second.Items[0].Seq != 1 || second.NextCursor != nil {
		t.Errorf("second page = %+v, %v", second, err)
	}

	// A cursor of one project isn't accepted for another.
	_, err = svc.ListActivity(ctx, "u", "other", model.PageRequest{Limit: 2, Cursor: *first.NextCursor})
	if code := apperr.From(err).Code; code != apperr.CodeInvalidCursor {
		t.Errorf("other project = %v", err)
	}

	hidden, err := NewActivityService(ActivityDeps{
		Store: store, Projects: projectReaderFake{err: model.ErrNotFound}, Cursor: codec,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hidden.ListActivity(ctx, "u", "p", model.PageRequest{Limit: 2}); apperr.From(err).Code != apperr.CodeNotFound {
		t.Errorf("hidden project = %v, want not_found", err)
	}
}

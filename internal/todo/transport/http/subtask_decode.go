package httptransport

import (
	"context"
	"net/http"
	"strings"

	todoapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/todo"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func decodeListSubtasks(ctx context.Context, r *http.Request) (any, error) {
	userID, page, err := list(ctx, r, "tid")
	if err != nil {
		return nil, err
	}
	return endpoint.ListSubtasksRequest{UserID: userID, TodoID: r.PathValue("tid"), Page: page}, nil
}

func decodeCreateSubtask(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "tid")
	if err != nil {
		return nil, err
	}
	var body todoapi.SubtaskCreate
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	title := strings.TrimSpace(body.Title)
	var v validation
	v.title("title", title)
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.CreateSubtaskRequest{UserID: userID, TodoID: r.PathValue("tid"), Title: title}, nil
}

func decodeUpdateSubtask(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "sid")
	if err != nil {
		return nil, err
	}
	var body todoapi.SubtaskUpdate
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	var v validation
	if body.Title == nil && body.Done == nil {
		v.add("body", "must have at least one field")
	}
	if body.Title != nil {
		*body.Title = strings.TrimSpace(*body.Title)
		v.title("title", *body.Title)
	}
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.UpdateSubtaskRequest{
		UserID:    userID,
		SubtaskID: r.PathValue("sid"),
		Patch:     model.SubtaskPatch{Title: body.Title, Done: body.Done},
	}, nil
}

func decodeDeleteSubtask(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "sid")
	if err != nil {
		return nil, err
	}
	return endpoint.DeleteSubtaskRequest{UserID: userID, SubtaskID: r.PathValue("sid")}, nil
}

func decodeMoveSubtask(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "sid")
	if err != nil {
		return nil, err
	}
	var body todoapi.SubtaskMove
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	var v validation
	v.moveRefs(body.BeforeId, body.AfterId)
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.MoveSubtaskRequest{
		UserID:    userID,
		SubtaskID: r.PathValue("sid"),
		Move:      model.SubtaskMove{BeforeID: body.BeforeId, AfterID: body.AfterId},
	}, nil
}

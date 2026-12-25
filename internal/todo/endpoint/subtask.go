package endpoint

import (
	"context"

	kitendpoint "github.com/go-kit/kit/endpoint"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// SubtaskEndpoints are the endpoints of the subtasks. Each takes the request
// type of its name. The transport validates the requests.
type SubtaskEndpoints struct {
	ListSubtasks  kitendpoint.Endpoint // SubtaskPageResponse
	CreateSubtask kitendpoint.Endpoint // SubtaskResponse
	UpdateSubtask kitendpoint.Endpoint // SubtaskResponse
	DeleteSubtask kitendpoint.Endpoint // EmptyResponse
	MoveSubtask   kitendpoint.Endpoint // SubtaskResponse
}

// The requests. UserID is the caller.
type (
	// ListSubtasksRequest is the request of ListSubtasks.
	ListSubtasksRequest struct {
		UserID string
		TodoID string
		Page   model.PageRequest
	}
	// CreateSubtaskRequest is the request of CreateSubtask.
	CreateSubtaskRequest struct{ UserID, TodoID, Title string }
	// UpdateSubtaskRequest is the request of UpdateSubtask.
	UpdateSubtaskRequest struct {
		UserID    string
		SubtaskID string
		Patch     model.SubtaskPatch
	}
	// DeleteSubtaskRequest is the request of DeleteSubtask.
	DeleteSubtaskRequest struct{ UserID, SubtaskID string }
	// MoveSubtaskRequest is the request of MoveSubtask.
	MoveSubtaskRequest struct {
		UserID    string
		SubtaskID string
		Move      model.SubtaskMove
	}
)

// The responses.
type (
	// SubtaskResponse is one subtask.
	SubtaskResponse struct{ Subtask model.Subtask }
	// SubtaskPageResponse is a page of subtasks.
	SubtaskPageResponse struct{ Page model.Page[model.Subtask] }
)

// MakeSubtaskEndpoints returns the endpoints of svc.
func MakeSubtaskEndpoints(svc model.SubtaskService) SubtaskEndpoints {
	return SubtaskEndpoints{
		ListSubtasks: adapt(func(ctx context.Context, r ListSubtasksRequest) (any, error) {
			p, err := svc.ListSubtasks(ctx, r.UserID, r.TodoID, r.Page)
			return respond(SubtaskPageResponse{Page: p}, err)
		}),
		CreateSubtask: adapt(func(ctx context.Context, r CreateSubtaskRequest) (any, error) {
			s, err := svc.CreateSubtask(ctx, r.UserID, r.TodoID, r.Title)
			return respond(SubtaskResponse{Subtask: s}, err)
		}),
		UpdateSubtask: adapt(func(ctx context.Context, r UpdateSubtaskRequest) (any, error) {
			s, err := svc.UpdateSubtask(ctx, r.UserID, r.SubtaskID, r.Patch)
			return respond(SubtaskResponse{Subtask: s}, err)
		}),
		DeleteSubtask: adapt(func(ctx context.Context, r DeleteSubtaskRequest) (any, error) {
			return respond(EmptyResponse{}, svc.DeleteSubtask(ctx, r.UserID, r.SubtaskID))
		}),
		MoveSubtask: adapt(func(ctx context.Context, r MoveSubtaskRequest) (any, error) {
			s, err := svc.MoveSubtask(ctx, r.UserID, r.SubtaskID, r.Move)
			return respond(SubtaskResponse{Subtask: s}, err)
		}),
	}
}

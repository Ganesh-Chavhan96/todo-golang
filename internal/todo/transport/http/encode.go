package httptransport

import (
	"context"
	"fmt"
	"net/http"

	kithttp "github.com/go-kit/kit/transport/http"

	todoapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/todo"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// responseAs returns response as a T. A response of another type is a bug of
// the endpoint, and the error encoder makes it a 500.
func responseAs[T any](response any) (T, error) {
	r, ok := response.(T)
	if !ok {
		return r, fmt.Errorf("encode response: it is %T, not %T", response, r)
	}
	return r, nil
}

func projectBody(p model.ProjectView) todoapi.Project {
	return todoapi.Project{
		Id:          p.ID,
		OwnerId:     p.OwnerID,
		Name:        p.Name,
		Description: p.Description,
		Role:        todoapi.Role(p.Role),
		Shared:      p.Shared,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}

func userBody(u model.UserSummary) todoapi.UserSummary {
	return todoapi.UserSummary{Id: u.ID, Username: u.Username, DisplayName: u.DisplayName}
}

func memberBody(m model.MemberView) todoapi.Member {
	return todoapi.Member{User: userBody(m.User), Role: todoapi.Role(m.Role), JoinedAt: m.JoinedAt}
}

func invitationBody(i model.InvitationView) todoapi.Invitation {
	return todoapi.Invitation{
		Id:          i.ID,
		ProjectId:   i.ProjectID,
		ProjectName: i.ProjectName,
		Inviter:     userBody(i.Inviter),
		Invitee:     userBody(i.Invitee),
		Status:      todoapi.InvitationStatus(i.Status),
		ExpiresAt:   i.ExpiresAt,
		CreatedAt:   i.CreatedAt,
		RespondedAt: i.RespondedAt,
	}
}

func todoBody(t model.Todo) todoapi.Todo {
	return todoapi.Todo{
		Id:              t.ID,
		ProjectId:       t.ProjectID,
		Title:           t.Title,
		Description:     t.Description,
		Status:          todoapi.TodoStatus(t.Status),
		Priority:        todoapi.Priority(t.Priority),
		DueDate:         t.DueDate,
		AssigneeId:      t.AssigneeID,
		CreatorId:       t.CreatorID,
		Position:        t.Position,
		Version:         t.Version,
		SubtaskProgress: todoapi.SubtaskProgress{Done: t.Subtasks.Done, Total: t.Subtasks.Total},
		CreatedAt:       t.CreatedAt,
		UpdatedAt:       t.UpdatedAt,
	}
}

// trashedTodoBody is todoBody with the deletion. The generated type is flat, so
// the fields are copied one by one.
func trashedTodoBody(t model.TrashedTodo) todoapi.TrashedTodo {
	b := todoBody(t.Todo)
	return todoapi.TrashedTodo{
		Id:              b.Id,
		ProjectId:       b.ProjectId,
		Title:           b.Title,
		Description:     b.Description,
		Status:          b.Status,
		Priority:        b.Priority,
		DueDate:         b.DueDate,
		AssigneeId:      b.AssigneeId,
		CreatorId:       b.CreatorId,
		Position:        b.Position,
		Version:         b.Version,
		SubtaskProgress: b.SubtaskProgress,
		CreatedAt:       b.CreatedAt,
		UpdatedAt:       b.UpdatedAt,
		DeletedAt:       t.DeletedAt,
		DeletedBy:       t.DeletedBy,
	}
}

func subtaskBody(s model.Subtask) todoapi.Subtask {
	return todoapi.Subtask{
		Id:        s.ID,
		TodoId:    s.TodoID,
		Title:     s.Title,
		Done:      s.Done,
		Position:  s.Position,
		CreatedAt: s.CreatedAt,
		UpdatedAt: s.UpdatedAt,
	}
}

// items converts the items of a page. The result is never nil, so that it
// marshals to [].
func items[From, To any](from []From, convert func(From) To) []To {
	to := make([]To, len(from))
	for i, item := range from {
		to[i] = convert(item)
	}
	return to
}

func encodeProject(status int) kithttp.EncodeResponseFunc {
	return func(_ context.Context, w http.ResponseWriter, response any) error {
		r, err := responseAs[endpoint.ProjectResponse](response)
		if err != nil {
			return err
		}
		httpx.WriteJSON(w, status, projectBody(r.Project))
		return nil
	}
}

func encodeTodo(status int) kithttp.EncodeResponseFunc {
	return func(_ context.Context, w http.ResponseWriter, response any) error {
		r, err := responseAs[endpoint.TodoResponse](response)
		if err != nil {
			return err
		}
		httpx.WriteJSON(w, status, todoBody(r.Todo))
		return nil
	}
}

func encodeInvitation(status int) kithttp.EncodeResponseFunc {
	return func(_ context.Context, w http.ResponseWriter, response any) error {
		r, err := responseAs[endpoint.InvitationResponse](response)
		if err != nil {
			return err
		}
		httpx.WriteJSON(w, status, invitationBody(r.Invitation))
		return nil
	}
}

func encodeProjectPage(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.ProjectPageResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, todoapi.ProjectPage{
		Items: items(r.Page.Items, projectBody), NextCursor: r.Page.NextCursor,
	})
	return nil
}

func encodeMemberPage(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.MemberPageResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, todoapi.MemberPage{
		Items: items(r.Page.Items, memberBody), NextCursor: r.Page.NextCursor,
	})
	return nil
}

func encodeInvitationPage(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.InvitationPageResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, todoapi.InvitationPage{
		Items: items(r.Page.Items, invitationBody), NextCursor: r.Page.NextCursor,
	})
	return nil
}

func encodeNoContent(_ context.Context, w http.ResponseWriter, _ any) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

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

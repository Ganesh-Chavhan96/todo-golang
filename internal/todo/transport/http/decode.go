package httptransport

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	todoapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/todo"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// decodeBody is httpx.DecodeJSON that also rejects a null field, since a null
// would otherwise read as omitted. The fields named in nullable may be null. dst
// reads each of them as a json.RawMessage, for validation.nullableString.
func decodeBody(ctx context.Context, r *http.Request, dst any, nullable ...string) error {
	var body bytes.Buffer
	r.Body = io.NopCloser(io.TeeReader(r.Body, &body))
	if err := httpx.DecodeJSON(exchangeFrom(ctx).w, r, dst); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body.Bytes(), &fields); err != nil {
		return apperr.Internal(err) // DecodeJSON accepted it as an object
	}
	var v validation
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if string(fields[name]) == "null" && !slices.Contains(nullable, name) {
			v.add(name, "must not be null")
		}
	}
	return v.err()
}

// principal returns the Principal that authn.Middleware put in ctx.
func principal(ctx context.Context) (authn.Principal, error) {
	p, ok := authn.FromContext(ctx)
	if !ok {
		return authn.Principal{}, apperr.Unauthenticated("authentication required")
	}
	return p, nil
}

// caller returns the ID of the signed-in user and checks the path IDs with the
// names.
func caller(ctx context.Context, r *http.Request, names ...string) (string, error) {
	p, err := principal(ctx)
	if err != nil {
		return "", err
	}
	var v validation
	for _, name := range names {
		v.id(name, r.PathValue(name))
	}
	return p.UserID, v.err()
}

// list is caller for a list operation, which also takes a page.
func list(ctx context.Context, r *http.Request, names ...string) (string, model.PageRequest, error) {
	userID, err := caller(ctx, r, names...)
	if err != nil {
		return "", model.PageRequest{}, err
	}
	var v validation
	page := v.page(r.URL.Query())
	return userID, page, v.err()
}

func decodeListProjects(ctx context.Context, r *http.Request) (any, error) {
	userID, page, err := list(ctx, r)
	if err != nil {
		return nil, err
	}
	return endpoint.ListProjectsRequest{UserID: userID, Page: page}, nil
}

func decodeCreateProject(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r)
	if err != nil {
		return nil, err
	}
	var body todoapi.ProjectCreate
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	in := model.CreateProjectInput{Name: strings.TrimSpace(body.Name)}
	var v validation
	v.projectName("name", in.Name)
	if body.Description != nil {
		in.Description = *body.Description
		v.description("description", in.Description)
	}
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.CreateProjectRequest{UserID: userID, Input: in}, nil
}

func decodeGetProject(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	return endpoint.GetProjectRequest{UserID: userID, ProjectID: r.PathValue("id")}, nil
}

func decodeUpdateProject(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	var body todoapi.ProjectUpdate
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	var v validation
	if body.Name == nil && body.Description == nil {
		v.add("body", "must have at least one field")
	}
	if body.Name != nil {
		*body.Name = strings.TrimSpace(*body.Name)
		v.projectName("name", *body.Name)
	}
	if body.Description != nil {
		v.description("description", *body.Description)
	}
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.UpdateProjectRequest{
		UserID:    userID,
		ProjectID: r.PathValue("id"),
		Patch:     model.ProjectPatch{Name: body.Name, Description: body.Description},
	}, nil
}

func decodeDeleteProject(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	return endpoint.DeleteProjectRequest{UserID: userID, ProjectID: r.PathValue("id")}, nil
}

func decodeListMembers(ctx context.Context, r *http.Request) (any, error) {
	userID, page, err := list(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	return endpoint.ListMembersRequest{UserID: userID, ProjectID: r.PathValue("id"), Page: page}, nil
}

func decodeRemoveMember(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id", "uid")
	if err != nil {
		return nil, err
	}
	return endpoint.RemoveMemberRequest{
		UserID: userID, ProjectID: r.PathValue("id"), MemberID: r.PathValue("uid"),
	}, nil
}

func decodeLeaveProject(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	return endpoint.LeaveProjectRequest{UserID: userID, ProjectID: r.PathValue("id")}, nil
}

func decodeListProjectInvitations(ctx context.Context, r *http.Request) (any, error) {
	userID, page, err := list(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	return endpoint.ListProjectInvitationsRequest{UserID: userID, ProjectID: r.PathValue("id"), Page: page}, nil
}

func decodeCreateInvitation(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	var body todoapi.InvitationCreate
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	identifier := strings.TrimSpace(body.Identifier)
	var v validation
	v.identifier("identifier", identifier)
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.CreateInvitationRequest{
		UserID: userID, ProjectID: r.PathValue("id"), Identifier: identifier,
	}, nil
}

func decodeCancelInvitation(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id", "iid")
	if err != nil {
		return nil, err
	}
	return endpoint.CancelInvitationRequest{
		UserID: userID, ProjectID: r.PathValue("id"), InvitationID: r.PathValue("iid"),
	}, nil
}

func decodeListMyInvitations(ctx context.Context, r *http.Request) (any, error) {
	userID, page, err := list(ctx, r)
	if err != nil {
		return nil, err
	}
	return endpoint.ListMyInvitationsRequest{UserID: userID, Page: page}, nil
}

func decodeAcceptInvitation(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "iid")
	if err != nil {
		return nil, err
	}
	return endpoint.AcceptInvitationRequest{UserID: userID, InvitationID: r.PathValue("iid")}, nil
}

func decodeDeclineInvitation(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "iid")
	if err != nil {
		return nil, err
	}
	return endpoint.DeclineInvitationRequest{UserID: userID, InvitationID: r.PathValue("iid")}, nil
}

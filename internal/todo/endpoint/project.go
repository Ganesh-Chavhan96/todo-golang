// Package endpoint holds the go-kit endpoints of the todo service.
package endpoint

import (
	"context"
	"fmt"

	kitendpoint "github.com/go-kit/kit/endpoint"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// ProjectEndpoints are the endpoints of the projects, members and invitations
// of the todo REST API. Each takes the request type of its name. The transport
// validates the requests.
type ProjectEndpoints struct {
	ListProjects           kitendpoint.Endpoint // ProjectPageResponse
	CreateProject          kitendpoint.Endpoint // ProjectResponse
	GetProject             kitendpoint.Endpoint // ProjectResponse
	UpdateProject          kitendpoint.Endpoint // ProjectResponse
	DeleteProject          kitendpoint.Endpoint // EmptyResponse
	ListMembers            kitendpoint.Endpoint // MemberPageResponse
	RemoveMember           kitendpoint.Endpoint // EmptyResponse
	LeaveProject           kitendpoint.Endpoint // EmptyResponse
	ListProjectInvitations kitendpoint.Endpoint // InvitationPageResponse
	CreateInvitation       kitendpoint.Endpoint // InvitationResponse
	CancelInvitation       kitendpoint.Endpoint // EmptyResponse
	ListMyInvitations      kitendpoint.Endpoint // InvitationPageResponse
	AcceptInvitation       kitendpoint.Endpoint // InvitationResponse
	DeclineInvitation      kitendpoint.Endpoint // InvitationResponse
}

// The requests. UserID is the caller.
type (
	// ListProjectsRequest is the request of ListProjects.
	ListProjectsRequest struct {
		UserID string
		Page   model.PageRequest
	}
	// CreateProjectRequest is the request of CreateProject.
	CreateProjectRequest struct {
		UserID string
		Input  model.CreateProjectInput
	}
	// GetProjectRequest is the request of GetProject.
	GetProjectRequest struct{ UserID, ProjectID string }
	// UpdateProjectRequest is the request of UpdateProject.
	UpdateProjectRequest struct {
		UserID    string
		ProjectID string
		Patch     model.ProjectPatch
	}
	// DeleteProjectRequest is the request of DeleteProject.
	DeleteProjectRequest struct{ UserID, ProjectID string }
	// ListMembersRequest is the request of ListMembers.
	ListMembersRequest struct {
		UserID    string
		ProjectID string
		Page      model.PageRequest
	}
	// RemoveMemberRequest is the request of RemoveMember.
	RemoveMemberRequest struct{ UserID, ProjectID, MemberID string }
	// LeaveProjectRequest is the request of LeaveProject.
	LeaveProjectRequest struct{ UserID, ProjectID string }
	// ListProjectInvitationsRequest is the request of ListProjectInvitations.
	ListProjectInvitationsRequest struct {
		UserID    string
		ProjectID string
		Page      model.PageRequest
	}
	// CreateInvitationRequest is the request of CreateInvitation.
	CreateInvitationRequest struct{ UserID, ProjectID, Identifier string }
	// CancelInvitationRequest is the request of CancelInvitation.
	CancelInvitationRequest struct{ UserID, ProjectID, InvitationID string }
	// ListMyInvitationsRequest is the request of ListMyInvitations.
	ListMyInvitationsRequest struct {
		UserID string
		Page   model.PageRequest
	}
	// AcceptInvitationRequest is the request of AcceptInvitation.
	AcceptInvitationRequest struct{ UserID, InvitationID string }
	// DeclineInvitationRequest is the request of DeclineInvitation.
	DeclineInvitationRequest struct{ UserID, InvitationID string }
)

// The responses.
type (
	// ProjectResponse is one project.
	ProjectResponse struct{ Project model.ProjectView }
	// ProjectPageResponse is a page of projects.
	ProjectPageResponse struct{ Page model.Page[model.ProjectView] }
	// MemberPageResponse is a page of members.
	MemberPageResponse struct{ Page model.Page[model.MemberView] }
	// InvitationResponse is one invitation.
	InvitationResponse struct{ Invitation model.InvitationView }
	// InvitationPageResponse is a page of invitations.
	InvitationPageResponse struct {
		Page model.Page[model.InvitationView]
	}
	// EmptyResponse is the response of an operation that returns nothing.
	EmptyResponse struct{}
)

// MakeProjectEndpoints returns the endpoints of svc.
func MakeProjectEndpoints(svc model.Service) ProjectEndpoints {
	return ProjectEndpoints{
		ListProjects: adapt(func(ctx context.Context, r ListProjectsRequest) (any, error) {
			p, err := svc.ListProjects(ctx, r.UserID, r.Page)
			return respond(ProjectPageResponse{Page: p}, err)
		}),
		CreateProject: adapt(func(ctx context.Context, r CreateProjectRequest) (any, error) {
			p, err := svc.CreateProject(ctx, r.UserID, r.Input)
			return respond(ProjectResponse{Project: p}, err)
		}),
		GetProject: adapt(func(ctx context.Context, r GetProjectRequest) (any, error) {
			p, err := svc.GetProject(ctx, r.UserID, r.ProjectID)
			return respond(ProjectResponse{Project: p}, err)
		}),
		UpdateProject: adapt(func(ctx context.Context, r UpdateProjectRequest) (any, error) {
			p, err := svc.UpdateProject(ctx, r.UserID, r.ProjectID, r.Patch)
			return respond(ProjectResponse{Project: p}, err)
		}),
		DeleteProject: adapt(func(ctx context.Context, r DeleteProjectRequest) (any, error) {
			return respond(EmptyResponse{}, svc.DeleteProject(ctx, r.UserID, r.ProjectID))
		}),
		ListMembers: adapt(func(ctx context.Context, r ListMembersRequest) (any, error) {
			p, err := svc.ListMembers(ctx, r.UserID, r.ProjectID, r.Page)
			return respond(MemberPageResponse{Page: p}, err)
		}),
		RemoveMember: adapt(func(ctx context.Context, r RemoveMemberRequest) (any, error) {
			return respond(EmptyResponse{}, svc.RemoveMember(ctx, r.UserID, r.ProjectID, r.MemberID))
		}),
		LeaveProject: adapt(func(ctx context.Context, r LeaveProjectRequest) (any, error) {
			return respond(EmptyResponse{}, svc.LeaveProject(ctx, r.UserID, r.ProjectID))
		}),
		ListProjectInvitations: adapt(func(ctx context.Context, r ListProjectInvitationsRequest) (any, error) {
			p, err := svc.ListProjectInvitations(ctx, r.UserID, r.ProjectID, r.Page)
			return respond(InvitationPageResponse{Page: p}, err)
		}),
		CreateInvitation: adapt(func(ctx context.Context, r CreateInvitationRequest) (any, error) {
			inv, err := svc.CreateInvitation(ctx, r.UserID, r.ProjectID, r.Identifier)
			return respond(InvitationResponse{Invitation: inv}, err)
		}),
		CancelInvitation: adapt(func(ctx context.Context, r CancelInvitationRequest) (any, error) {
			return respond(EmptyResponse{}, svc.CancelInvitation(ctx, r.UserID, r.ProjectID, r.InvitationID))
		}),
		ListMyInvitations: adapt(func(ctx context.Context, r ListMyInvitationsRequest) (any, error) {
			p, err := svc.ListMyInvitations(ctx, r.UserID, r.Page)
			return respond(InvitationPageResponse{Page: p}, err)
		}),
		AcceptInvitation: adapt(func(ctx context.Context, r AcceptInvitationRequest) (any, error) {
			inv, err := svc.AcceptInvitation(ctx, r.UserID, r.InvitationID)
			return respond(InvitationResponse{Invitation: inv}, err)
		}),
		DeclineInvitation: adapt(func(ctx context.Context, r DeclineInvitationRequest) (any, error) {
			inv, err := svc.DeclineInvitation(ctx, r.UserID, r.InvitationID)
			return respond(InvitationResponse{Invitation: inv}, err)
		}),
	}
}

// respond returns response, or nothing if err isn't nil.
func respond(response any, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return response, nil
}

// adapt adapts f to an endpoint. A request of another type is a bug of the
// transport, and an internal error.
func adapt[Request any](f func(context.Context, Request) (any, error)) kitendpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		r, ok := request.(Request)
		if !ok {
			return nil, fmt.Errorf("endpoint: request is %T, not %T", request, *new(Request))
		}
		return f(ctx, r)
	}
}

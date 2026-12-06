package httpadapter

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"joon/internal/adapter/inbound/http/api"
	"joon/internal/domain"
	"joon/internal/usecase/command"
	"joon/internal/usecase/query"
)

// Server implements the generated strict server interface by delegating to the
// CQRS use case handlers. It is intentionally thin: binding/validation happens
// here, business rules live in the use cases and domain.
type Server struct {
	list   *query.ListTasks
	create *command.CreateTask
	update *command.UpdateTask
	del    *command.DeleteTask
}

var _ api.StrictServerInterface = (*Server)(nil)

// NewServer wires the use case handlers into the HTTP server implementation.
func NewServer(
	list *query.ListTasks,
	create *command.CreateTask,
	update *command.UpdateTask,
	del *command.DeleteTask,
) *Server {
	return &Server{list: list, create: create, update: update, del: del}
}

// ListTasks handles GET /api/v1/tasks.
func (s *Server) ListTasks(ctx context.Context, req api.ListTasksRequestObject) (api.ListTasksResponseObject, error) {
	filter := domain.FilterAll
	if req.Params.Status != nil {
		switch *req.Params.Status {
		case api.Active:
			filter = domain.FilterActive
		case api.Done:
			filter = domain.FilterDone
		case api.All:
			filter = domain.FilterAll
		default:
			return api.ListTasks400ApplicationProblemPlusJSONResponse{
				BadRequestApplicationProblemPlusJSONResponse: badRequest(ctx, "invalid status filter"),
			}, nil
		}
	}

	tasks, err := s.list.Handle(ctx, filter)
	if err != nil {
		return nil, err
	}

	out := make(api.ListTasks200JSONResponse, 0, len(tasks))
	for _, t := range tasks {
		item, err := toAPI(t)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// CreateTask handles POST /api/v1/tasks.
func (s *Server) CreateTask(ctx context.Context, req api.CreateTaskRequestObject) (api.CreateTaskResponseObject, error) {
	if req.Body == nil {
		return api.CreateTask400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: badRequest(ctx, "request body is required"),
		}, nil
	}

	task, err := s.create.Handle(ctx, command.CreateTaskCmd{Title: req.Body.Title})
	if err != nil {
		if isValidationError(err) {
			return api.CreateTask400ApplicationProblemPlusJSONResponse{
				BadRequestApplicationProblemPlusJSONResponse: badRequest(ctx, err.Error()),
			}, nil
		}
		return nil, err
	}

	item, err := toAPI(task)
	if err != nil {
		return nil, err
	}
	return api.CreateTask201JSONResponse(item), nil
}

// UpdateTask handles PATCH /api/v1/tasks/{id}.
func (s *Server) UpdateTask(ctx context.Context, req api.UpdateTaskRequestObject) (api.UpdateTaskResponseObject, error) {
	if req.Body == nil {
		return api.UpdateTask400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: badRequest(ctx, "request body is required"),
		}, nil
	}
	if req.Body.Version < 0 {
		return api.UpdateTask400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: badRequest(ctx, "version must be non-negative"),
		}, nil
	}

	task, err := s.update.Handle(ctx, command.UpdateTaskCmd{
		ID:      domain.TaskID(req.Id.String()),
		Title:   req.Body.Title,
		Done:    req.Body.Done,
		Version: uint64(req.Body.Version),
	})
	switch {
	case isValidationError(err):
		return api.UpdateTask400ApplicationProblemPlusJSONResponse{
			BadRequestApplicationProblemPlusJSONResponse: badRequest(ctx, err.Error()),
		}, nil
	case errors.Is(err, domain.ErrTaskNotFound):
		return api.UpdateTask404ApplicationProblemPlusJSONResponse{
			NotFoundApplicationProblemPlusJSONResponse: notFoundProblem(ctx, "task not found"),
		}, nil
	case errors.Is(err, domain.ErrVersionConflict):
		return api.UpdateTask409ApplicationProblemPlusJSONResponse{
			ConflictApplicationProblemPlusJSONResponse: conflictProblem(ctx, "task was modified concurrently"),
		}, nil
	case err != nil:
		return nil, err
	}

	item, err := toAPI(task)
	if err != nil {
		return nil, err
	}
	return api.UpdateTask200JSONResponse(item), nil
}

// DeleteTask handles DELETE /api/v1/tasks/{id}.
func (s *Server) DeleteTask(ctx context.Context, req api.DeleteTaskRequestObject) (api.DeleteTaskResponseObject, error) {
	err := s.del.Handle(ctx, domain.TaskID(req.Id.String()))
	if errors.Is(err, domain.ErrTaskNotFound) {
		return api.DeleteTask404ApplicationProblemPlusJSONResponse{
			NotFoundApplicationProblemPlusJSONResponse: notFoundProblem(ctx, "task not found"),
		}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.DeleteTask204Response{}, nil
}

func isValidationError(err error) bool {
	return errors.Is(err, domain.ErrTaskTitleEmpty) ||
		errors.Is(err, domain.ErrTaskTitleTooLong) ||
		errors.Is(err, domain.ErrTaskTitleInvalid)
}

func toAPI(t domain.Task) (api.Task, error) {
	id, err := uuid.Parse(string(t.ID))
	if err != nil {
		return api.Task{}, err
	}
	return api.Task{
		Id:        id,
		Title:     t.Title.String(),
		Done:      t.Done,
		Version:   int64(t.Version),
		CreatedAt: t.CreatedAt,
		UpdatedAt: t.UpdatedAt,
	}, nil
}

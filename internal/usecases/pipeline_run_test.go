package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/Ti-mo-k/PipelineWatch/internal/domain"
)

type fakePipelineRepo struct {
	create func(context.Context, domain.CreatePipelineRunRequest) (domain.PipelineRun, error)
	list   func(context.Context, domain.ListPipelineRunsFilter) ([]domain.PipelineRun, error)

	listCalls int
	gotFilter domain.ListPipelineRunsFilter
}

func (f *fakePipelineRepo) Create(
	ctx context.Context,
	req domain.CreatePipelineRunRequest,
) (domain.PipelineRun, error) {
	if f.create != nil {
		return f.create(ctx, req)
	}
	return domain.PipelineRun{}, nil
}

func (f *fakePipelineRepo) List(
	ctx context.Context,
	filter domain.ListPipelineRunsFilter,
) ([]domain.PipelineRun, error) {
	f.listCalls++
	f.gotFilter = filter
	if f.list != nil {
		return f.list(ctx, filter)
	}
	return []domain.PipelineRun{}, nil
}

func TestListPipelineRunsValidStatus(t *testing.T) {
	statuses := []struct {
		name   string
		status string
	}{
		{name: "empty", status: ""},
		{name: "queued", status: "queued"},
		{name: "in_progress", status: "in_progress"},
		{name: "completed", status: "completed"},
	}

	for _, tc := range statuses {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakePipelineRepo{}
			uc := NewPipelineRunUsecase(repo)

			_, err := uc.ListPipelineRuns(context.Background(), domain.ListPipelineRunsFilter{
				Status: tc.status,
				Limit:  10,
			})
			if err != nil {
				t.Fatalf("ListPipelineRuns() error = %v", err)
			}
			if repo.listCalls != 1 {
				t.Fatalf("repository List calls = %d, want 1", repo.listCalls)
			}
			if repo.gotFilter.Status != tc.status {
				t.Fatalf("status passed to repository = %q, want %q", repo.gotFilter.Status, tc.status)
			}
		})
	}
}

func TestListPipelineRunsInvalidStatus(t *testing.T) {
	repo := &fakePipelineRepo{}
	uc := NewPipelineRunUsecase(repo)

	_, err := uc.ListPipelineRuns(context.Background(), domain.ListPipelineRunsFilter{
		Status: "failed",
		Limit:  10,
	})
	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("error = %v, want ErrInvalidStatus", err)
	}
	if repo.listCalls != 0 {
		t.Fatalf("repository List calls = %d, want 0", repo.listCalls)
	}
}

func TestListPipelineRunsPagination(t *testing.T) {
	tests := []struct {
		name       string
		filter     domain.ListPipelineRunsFilter
		wantLimit  int
		wantOffset int
	}{
		{
			name:       "zero limit defaults to 20",
			filter:     domain.ListPipelineRunsFilter{},
			wantLimit:  20,
			wantOffset: 0,
		},
		{
			name:       "negative limit defaults to 20",
			filter:     domain.ListPipelineRunsFilter{Limit: -3},
			wantLimit:  20,
			wantOffset: 0,
		},
		{
			name:       "limit above 100 is capped",
			filter:     domain.ListPipelineRunsFilter{Limit: 250, Offset: 5},
			wantLimit:  100,
			wantOffset: 5,
		},
		{
			name:       "limit of 100 is kept",
			filter:     domain.ListPipelineRunsFilter{Limit: 100, Offset: 1},
			wantLimit:  100,
			wantOffset: 1,
		},
		{
			name:       "explicit limit and offset are kept",
			filter:     domain.ListPipelineRunsFilter{Limit: 15, Offset: 30, Repository: "acme/app"},
			wantLimit:  15,
			wantOffset: 30,
		},
		{
			name:       "negative offset becomes 0",
			filter:     domain.ListPipelineRunsFilter{Limit: 10, Offset: -8},
			wantLimit:  10,
			wantOffset: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakePipelineRepo{}
			uc := NewPipelineRunUsecase(repo)

			_, err := uc.ListPipelineRuns(context.Background(), tc.filter)
			if err != nil {
				t.Fatalf("ListPipelineRuns() error = %v", err)
			}
			if repo.gotFilter.Limit != tc.wantLimit {
				t.Fatalf("limit = %d, want %d", repo.gotFilter.Limit, tc.wantLimit)
			}
			if repo.gotFilter.Offset != tc.wantOffset {
				t.Fatalf("offset = %d, want %d", repo.gotFilter.Offset, tc.wantOffset)
			}
			if repo.gotFilter.Repository != tc.filter.Repository {
				t.Fatalf("repository = %q, want %q", repo.gotFilter.Repository, tc.filter.Repository)
			}
		})
	}
}

func TestCreatePipelineRunForwardsToRepository(t *testing.T) {
	req := domain.CreatePipelineRunRequest{
		Repository:   "acme/app",
		WorkflowName: "ci",
		Branch:       "main",
		CommitSHA:    "abc123",
		Status:       "queued",
	}
	want := domain.PipelineRun{ID: 7, Repository: req.Repository, Status: req.Status}

	var gotReq domain.CreatePipelineRunRequest
	repo := &fakePipelineRepo{
		create: func(_ context.Context, got domain.CreatePipelineRunRequest) (domain.PipelineRun, error) {
			gotReq = got
			return want, nil
		},
	}
	uc := NewPipelineRunUsecase(repo)

	got, err := uc.CreatePipelineRun(context.Background(), req)
	if err != nil {
		t.Fatalf("CreatePipelineRun() error = %v", err)
	}
	if gotReq != req {
		t.Fatalf("request passed to repository = %+v, want %+v", gotReq, req)
	}
	if got != want {
		t.Fatalf("run = %+v, want %+v", got, want)
	}
}

func TestCreatePipelineRunReturnsRepositoryError(t *testing.T) {
	repoErr := errors.New("db down")
	repo := &fakePipelineRepo{
		create: func(context.Context, domain.CreatePipelineRunRequest) (domain.PipelineRun, error) {
			return domain.PipelineRun{}, repoErr
		},
	}
	uc := NewPipelineRunUsecase(repo)

	_, err := uc.CreatePipelineRun(context.Background(), domain.CreatePipelineRunRequest{})
	if !errors.Is(err, repoErr) {
		t.Fatalf("error = %v, want %v", err, repoErr)
	}
}

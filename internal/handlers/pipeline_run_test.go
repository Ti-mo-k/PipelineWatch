package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Ti-mo-k/PipelineWatch/internal/domain"
	"github.com/Ti-mo-k/PipelineWatch/internal/usecases"
)

type fakePipelineRepo struct {
	createErr error
	listErr   error
	runs      []domain.PipelineRun
	gotFilter domain.ListPipelineRunsFilter
}

func (f *fakePipelineRepo) Create(
	_ context.Context,
	req domain.CreatePipelineRunRequest,
) (domain.PipelineRun, error) {
	if f.createErr != nil {
		return domain.PipelineRun{}, f.createErr
	}
	return domain.PipelineRun{
		ID:           1,
		Repository:   req.Repository,
		WorkflowName: req.WorkflowName,
		Branch:       req.Branch,
		CommitSHA:    req.CommitSHA,
		Status:       req.Status,
		Conclusion:   req.Conclusion,
	}, nil
}

func (f *fakePipelineRepo) List(
	_ context.Context,
	filter domain.ListPipelineRunsFilter,
) ([]domain.PipelineRun, error) {
	f.gotFilter = filter
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.runs == nil {
		return []domain.PipelineRun{}, nil
	}
	return f.runs, nil
}

func newTestHandler(repo *fakePipelineRepo) *PipelineRunHandler {
	return NewPipelineRunHandler(usecases.NewPipelineRunUsecase(repo))
}

func TestCreateSuccess(t *testing.T) {
	handler := newTestHandler(&fakePipelineRepo{})
	body := `{
		"repository": "acme/app",
		"workflow_name": "ci",
		"branch": "main",
		"commit_sha": "abc123",
		"status": "queued"
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pipeline-runs", strings.NewReader(body))
	rec := httptest.NewRecorder()

	handler.Create(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}

	var run domain.PipelineRun
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if run.ID != 1 || run.Repository != "acme/app" || run.Status != "queued" {
		t.Fatalf("run = %+v", run)
	}
}

func TestCreateInvalidJSON(t *testing.T) {
	handler := newTestHandler(&fakePipelineRepo{})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pipeline-runs", strings.NewReader("{"))
	rec := httptest.NewRecorder()

	handler.Create(rec, req)

	assertError(t, rec, http.StatusBadRequest, "invalid JSON request")
}

func TestCreateRepositoryError(t *testing.T) {
	handler := newTestHandler(&fakePipelineRepo{createErr: errors.New("db down")})
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/pipeline-runs",
		strings.NewReader(`{"repository":"acme/app","status":"queued"}`),
	)
	rec := httptest.NewRecorder()

	handler.Create(rec, req)

	assertError(t, rec, http.StatusInternalServerError, "could not create pipeline run")
}

func TestListSuccess(t *testing.T) {
	repo := &fakePipelineRepo{
		runs: []domain.PipelineRun{{
			ID:         4,
			Repository: "acme/app",
			Status:     "completed",
		}},
	}
	handler := newTestHandler(repo)
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/pipeline-runs?status=completed&repository=acme/app&limit=5&offset=10",
		nil,
	)
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var runs []domain.PipelineRun
	if err := json.Unmarshal(rec.Body.Bytes(), &runs); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(runs) != 1 || runs[0].ID != 4 {
		t.Fatalf("runs = %+v", runs)
	}
	if repo.gotFilter.Status != "completed" || repo.gotFilter.Repository != "acme/app" {
		t.Fatalf("filter = %+v", repo.gotFilter)
	}
	if repo.gotFilter.Limit != 5 || repo.gotFilter.Offset != 10 {
		t.Fatalf("pagination = limit %d offset %d", repo.gotFilter.Limit, repo.gotFilter.Offset)
	}
}

func TestListEmptyArray(t *testing.T) {
	handler := newTestHandler(&fakePipelineRepo{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/pipeline-runs", nil)
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("body = %s, want []", rec.Body.String())
	}
}

func TestListInvalidQuery(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		message string
	}{
		{name: "limit", query: "limit=abc", message: "limit must be a valid integer"},
		{name: "offset", query: "offset=nope", message: "offset must be a valid integer"},
		{name: "status", query: "status=failed", message: "invalid pipeline run status: failed"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			handler := newTestHandler(&fakePipelineRepo{})
			req := httptest.NewRequest(http.MethodGet, "/api/v1/pipeline-runs?"+tc.query, nil)
			rec := httptest.NewRecorder()

			handler.List(rec, req)

			assertError(t, rec, http.StatusBadRequest, tc.message)
		})
	}
}

func TestListRepositoryError(t *testing.T) {
	handler := newTestHandler(&fakePipelineRepo{listErr: errors.New("db down")})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/pipeline-runs", nil)
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	assertError(t, rec, http.StatusInternalServerError, "could not list pipeline runs")
}

func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, status, rec.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body["error"] != message {
		t.Fatalf("error = %q, want %q", body["error"], message)
	}
}

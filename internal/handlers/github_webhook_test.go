package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testWebhookSecret = "test-webhook-secret"

func signGitHubBody(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func newGitHubRequest(t *testing.T, body, signature, event string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", strings.NewReader(body))
	if signature != "" {
		req.Header.Set("X-Hub-Signature-256", signature)
	}
	if event != "" {
		req.Header.Set("X-GitHub-Event", event)
	}
	return req
}

func TestGitHubWebhookValidWorkflowRun(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", testWebhookSecret)

	body := `{
		"action": "completed",
		"workflow_run": {"id": 1, "name": "CI", "head_branch": "main", "head_sha": "abc123", "status": "completed", "conclusion": "success"}
	}`
	req := newGitHubRequest(t, body, signGitHubBody(body, testWebhookSecret), "workflow_run")
	rec := httptest.NewRecorder()

	GitHubWebhook(rec, req)

	assertGitHubStatus(t, rec, "accepted")
}

func assertGitHubStatus(t *testing.T, rec *httptest.ResponseRecorder, status string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != `{"status":"`+status+`"}` {
		t.Fatalf("body = %s, want status %s", rec.Body.String(), status)
	}
}

func TestGitHubWebhookInvalidSignature(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", testWebhookSecret)

	body := `{"action":"completed"}`
	req := newGitHubRequest(t, body, signGitHubBody(body+" ", testWebhookSecret), "workflow_run")
	rec := httptest.NewRecorder()

	GitHubWebhook(rec, req)

	assertError(t, rec, http.StatusUnauthorized, "invalid signature")
}

func TestGitHubWebhookMissingSignature(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", testWebhookSecret)

	req := newGitHubRequest(t, `{"action":"completed"}`, "", "workflow_run")
	rec := httptest.NewRecorder()

	GitHubWebhook(rec, req)

	assertError(t, rec, http.StatusUnauthorized, "invalid signature")
}

func TestGitHubWebhookMalformedJSON(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", testWebhookSecret)

	body := `{"action":`
	req := newGitHubRequest(t, body, signGitHubBody(body, testWebhookSecret), "workflow_run")
	rec := httptest.NewRecorder()

	GitHubWebhook(rec, req)

	assertError(t, rec, http.StatusBadRequest, "invalid JSON request")
}

func TestGitHubWebhookPing(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", testWebhookSecret)

	body := `{"zen":"keep it logically awesome"}`
	req := newGitHubRequest(t, body, signGitHubBody(body, testWebhookSecret), "ping")
	rec := httptest.NewRecorder()

	GitHubWebhook(rec, req)

	assertGitHubStatus(t, rec, "pong")
}

func TestGitHubWebhookUnsupportedEvent(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", testWebhookSecret)

	body := `{"ref":"refs/heads/main"}`
	req := newGitHubRequest(t, body, signGitHubBody(body, testWebhookSecret), "push")
	rec := httptest.NewRecorder()

	GitHubWebhook(rec, req)

	assertGitHubStatus(t, rec, "ignored")
}

func TestGitHubWebhookInvalidSignatureBeforeJSON(t *testing.T) {
	t.Setenv("GITHUB_WEBHOOK_SECRET", testWebhookSecret)

	req := newGitHubRequest(t, `{`, "sha256=deadbeef", "workflow_run")
	rec := httptest.NewRecorder()

	GitHubWebhook(rec, req)

	assertError(t, rec, http.StatusUnauthorized, "invalid signature")
}

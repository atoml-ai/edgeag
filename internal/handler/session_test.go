package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestSession_Create(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "session-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	handler := NewPCAgentHandler()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"workspace":"/tmp/test","model":"gpt-4","max_turns":10}`
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/sessions", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(body))

	handler.CreateSession(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", w.Code, w.Body.String())
		return
	}

	var resp SessionResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.ID == "" {
		t.Error("expected non-empty session ID")
	}
	if resp.Workspace != "/tmp/test" {
		t.Errorf("expected workspace '/tmp/test', got '%s'", resp.Workspace)
	}
}

func TestSession_Create_Defaults(t *testing.T) {
	handler := NewPCAgentHandler()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{}`
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/sessions", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(body))

	handler.CreateSession(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", w.Code, w.Body.String())
		return
	}

	var resp SessionResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Workspace != "." {
		t.Errorf("expected default workspace '.', got '%s'", resp.Workspace)
	}
}

func TestSession_Create_BadRequest(t *testing.T) {
	handler := NewPCAgentHandler()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{invalid`
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/sessions", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(body))

	handler.CreateSession(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestSession_List(t *testing.T) {
	handler := NewPCAgentHandler()

	// Create a session first
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/sessions", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(`{"workspace":"/tmp/test"}`))
	handler.CreateSession(c)

	// List sessions
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request, _ = http.NewRequest("GET", "/api/v1/pc-agent/sessions", nil)

	handler.ListSessions(c2)

	if w2.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w2.Code)
	}

	var resp struct {
		Sessions []SessionResponse `json:"sessions"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if len(resp.Sessions) == 0 {
		t.Error("expected at least one session")
	}
}

func TestSession_Delete(t *testing.T) {
	handler := NewPCAgentHandler()

	// Create a session
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/sessions", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(`{"workspace":"/tmp/test"}`))
	handler.CreateSession(c)
	var resp SessionResponse
	json.Unmarshal(w.Body.Bytes(), &resp)

	// Delete the session
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request, _ = http.NewRequest("DELETE", "/api/v1/pc-agent/sessions/"+resp.ID, nil)
	c2.Params = []gin.Param{{Key: "id", Value: resp.ID}}

	handler.DeleteSession(c2)

	if w2.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", w2.Code, w2.Body.String())
	}
}

func TestSession_Delete_NotFound(t *testing.T) {
	handler := NewPCAgentHandler()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("DELETE", "/api/v1/pc-agent/sessions/nonexistent", nil)
	c.Params = []gin.Param{{Key: "id", Value: "nonexistent"}}

	handler.DeleteSession(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

func TestSession_Prompt_MissingSession(t *testing.T) {
	handler := NewPCAgentHandler()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"session_id":"nonexistent","content":"hello"}`
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/prompt", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Authorization", "Bearer test-token")
	c.Request.Body = io.NopCloser(strings.NewReader(body))

	handler.Prompt(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d: %s", w.Code, w.Body.String())
	}
}

func TestSession_Prompt_NoAuth(t *testing.T) {
	handler := NewPCAgentHandler()

	// Create a session
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/sessions", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(`{"workspace":"/tmp/test"}`))
	handler.CreateSession(c)
	var resp SessionResponse
	json.Unmarshal(w.Body.Bytes(), &resp)

	// Prompt without auth token — now allowed for local testing
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	body := `{"session_id":"` + resp.ID + `","content":"hello"}`
	c2.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/prompt", nil)
	c2.Request.Header.Set("Content-Type", "application/json")
	c2.Request.Body = io.NopCloser(strings.NewReader(body))

	handler.Prompt(c2)

	if w2.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", w2.Code, w2.Body.String())
	}
}

func TestSession_Prompt_EmptyContent(t *testing.T) {
	handler := NewPCAgentHandler()

	// Create a session
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/sessions", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(`{"workspace":"/tmp/test"}`))
	handler.CreateSession(c)
	var resp SessionResponse
	json.Unmarshal(w.Body.Bytes(), &resp)

	// Prompt with empty content
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	body := `{"session_id":"` + resp.ID + `","content":""}`
	c2.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/prompt", nil)
	c2.Request.Header.Set("Content-Type", "application/json")
	c2.Request.Header.Set("Authorization", "Bearer test-token")
	c2.Request.Body = io.NopCloser(strings.NewReader(body))

	handler.Prompt(c2)

	if w2.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d: %s", w2.Code, w2.Body.String())
	}
}

func TestSession_Confirm_MissingParams(t *testing.T) {
	handler := NewPCAgentHandler()

	// Create a session
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/sessions", nil)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Body = io.NopCloser(strings.NewReader(`{"workspace":"/tmp/test"}`))
	handler.CreateSession(c)
	var resp SessionResponse
	json.Unmarshal(w.Body.Bytes(), &resp)

	// Confirm without confirm_id
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request, _ = http.NewRequest("POST", "/api/v1/pc-agent/sessions/"+resp.ID+"/confirm", nil)
	c2.Params = []gin.Param{{Key: "id", Value: resp.ID}}
	c2.Request.Header.Set("Content-Type", "application/json")
	c2.Request.Body = io.NopCloser(strings.NewReader(`{"approved":true}`))

	handler.ConfirmTool(c2)

	if w2.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w2.Code)
	}
}

func TestSession_Events_MissingSession(t *testing.T) {
	handler := NewPCAgentHandler()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/api/v1/pc-agent/events/nonexistent", nil)
	c.Params = []gin.Param{{Key: "id", Value: "nonexistent"}}

	handler.Events(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

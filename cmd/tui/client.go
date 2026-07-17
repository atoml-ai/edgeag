package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const defaultServerURL = "http://127.0.0.1:20070"

type AgentClient struct {
	serverURL string
	http      *http.Client
}

func NewAgentClient(serverURL string) *AgentClient {
	if serverURL == "" {
		serverURL = defaultServerURL
	}
	return &AgentClient{
		serverURL: strings.TrimRight(serverURL, "/"),
		http:      &http.Client{},
	}
}

type SessionInfo struct {
	ID        string `json:"id"`
	Workspace string `json:"workspace"`
	Model     string `json:"model,omitempty"`
}

func (c *AgentClient) CreateSession(workspace, model string) (*SessionInfo, error) {
	body := fmt.Sprintf(`{"workspace":"%s","model":"%s","max_turns":30}`, workspace, model)
	resp, err := c.http.Post(
		c.serverURL+"/api/v1/pc-agent/sessions",
		"application/json",
		strings.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("create session: status %d", resp.StatusCode)
	}
	var info SessionInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, fmt.Errorf("decode session: %w", err)
	}
	return &info, nil
}

func (c *AgentClient) SendPrompt(sessionID, content, token string) error {
	body, _ := json.Marshal(map[string]string{
		"session_id": sessionID,
		"content":    content,
	})
	req, _ := http.NewRequest("POST", c.serverURL+"/api/v1/pc-agent/prompt", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("send prompt: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("send prompt: status %d", resp.StatusCode)
	}
	return nil
}

func (c *AgentClient) SendConfirm(sessionID, confirmID string, approved, trust bool) error {
	body, _ := json.Marshal(map[string]interface{}{
		"approved":   approved,
		"trust_tool": trust,
	})
	url := fmt.Sprintf("%s/api/v1/pc-agent/sessions/%s/confirm?confirm_id=%s", c.serverURL, sessionID, confirmID)
	resp, err := c.http.Post(url, "application/json", strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("send confirm: %w", err)
	}
	defer resp.Body.Close()
	return nil
}

type AgentEvent struct {
	Type       string `json:"type"`
	Content    string `json:"content,omitempty"`
	Error      string `json:"error,omitempty"`
	ToolName   string `json:"tool_name,omitempty"`
	ToolInput  string `json:"tool_input,omitempty"`
	ToolResult string `json:"tool_result,omitempty"`
	ConfirmID  string `json:"confirm_id,omitempty"`
	Backend    string `json:"backend,omitempty"` // LLM backend name (e.g. "ProxyClaw HTTP Backend")
	Model      string `json:"model,omitempty"`   // LLM model name
	IsError    bool   `json:"is_error,omitempty"` // Tool result is an error
}

func (c *AgentClient) ListenEvents(sessionID string) (<-chan AgentEvent, <-chan error) {
	eventCh := make(chan AgentEvent, 64)
	errCh := make(chan error, 1)

	go func() {
		defer close(eventCh)
		defer close(errCh)

		url := fmt.Sprintf("%s/api/v1/pc-agent/events/%s", c.serverURL, sessionID)
		resp, err := c.http.Get(url)
		if err != nil {
			errCh <- fmt.Errorf("connect SSE: %w", err)
			return
		}
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")
			var evt AgentEvent
			if err := json.Unmarshal([]byte(data), &evt); err != nil {
				continue
			}
			eventCh <- evt
		}
		if err := scanner.Err(); err != nil {
			errCh <- err
		}
	}()
	return eventCh, errCh
}

func (c *AgentClient) CloseSession(sessionID string) error {
	req, _ := http.NewRequest("DELETE", c.serverURL+"/api/v1/pc-agent/sessions/"+sessionID, nil)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type AgentClient struct {
	baseURL string
	http    *http.Client
}

func NewAgentClient(baseURL string) *AgentClient {
	return &AgentClient{strings.TrimRight(baseURL, "/"), &http.Client{Timeout: 20 * time.Second}}
}

type AgentError struct {
	Status  int
	Message string
}

func (e *AgentError) Error() string { return e.Message }

type AgentMessage struct {
	ID      int             `json:"id"`
	Role    string          `json:"role"`
	Status  string          `json:"status,omitempty"`
	Content json.RawMessage `json:"content"`
	jobID   string // Internal mapping; never serialized to clients or the agent.
}
type agentJob struct {
	ID      string          `json:"id"`
	Status  string          `json:"status"`
	Content json.RawMessage `json:"content"`
}

func (a *AgentClient) request(ctx context.Context, method, path string, body, output any) error {
	if a.baseURL == "" {
		return &AgentError{503, "Agent service is not configured."}
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := a.http.Do(req)
	if err != nil {
		return fmt.Errorf("contact agent service: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &AgentError{502, "Agent service request failed."}
	}
	return json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(output)
}

type Conversation struct {
	ID       string         `json:"id"`
	Messages []AgentMessage `json:"messages"`
}
type storedConversation struct {
	sync.Mutex
	Conversation
}
type ConversationService struct {
	sync.RWMutex
	users map[int64]map[string]*storedConversation
	agent *AgentClient
}

func NewConversationService(agent *AgentClient) *ConversationService {
	return &ConversationService{users: make(map[int64]map[string]*storedConversation), agent: agent}
}
func (s *ConversationService) Create(user int64) (Conversation, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Conversation{}, err
	}
	c := Conversation{ID: hex.EncodeToString(id[:]), Messages: []AgentMessage{}}
	s.Lock()
	defer s.Unlock()
	if s.users[user] == nil {
		s.users[user] = make(map[string]*storedConversation)
	}
	s.users[user][c.ID] = &storedConversation{Conversation: c}
	return c, nil
}
func (s *ConversationService) List(user int64) []map[string]string {
	s.RLock()
	defer s.RUnlock()
	out := []map[string]string{}
	for id := range s.users[user] {
		out = append(out, map[string]string{"id": id})
	}
	return out
}
func (s *ConversationService) owned(user int64, cid string) (*storedConversation, error) {
	s.RLock()
	c := s.users[user][cid]
	s.RUnlock()
	if c == nil {
		return nil, &AgentError{404, "Conversation not found."}
	}
	return c, nil
}
func (s *ConversationService) Get(user int64, cid string) (Conversation, error) {
	c, err := s.owned(user, cid)
	if err != nil {
		return Conversation{}, err
	}
	c.Lock()
	defer c.Unlock()
	return Conversation{ID: c.ID, Messages: append([]AgentMessage{}, c.Messages...)}, nil
}
func (s *ConversationService) Submit(ctx context.Context, user int64, cid, content string) (AgentMessage, error) {
	c, err := s.owned(user, cid)
	if err != nil {
		return AgentMessage{}, err
	}
	c.Lock()
	defer c.Unlock()
	if n := len(c.Messages); n > 0 && c.Messages[n-1].Status == "PENDING" {
		return AgentMessage{}, &AgentError{409, "This conversation already has a pending message."}
	}
	blocks, _ := json.Marshal([]any{map[string]any{"type": "text", "data": map[string]string{"text": content}}})
	c.Messages = append(c.Messages, AgentMessage{ID: len(c.Messages) + 1, Role: "user", Content: blocks})
	history := []AgentMessage{}
	for _, m := range c.Messages {
		if m.Status != "FAILED" {
			history = append(history, m)
		}
	}
	c.Messages = append(c.Messages, AgentMessage{ID: len(c.Messages) + 1, Role: "assistant", Status: "PENDING", Content: json.RawMessage(`[]`)})
	reply := &c.Messages[len(c.Messages)-1]
	var job agentJob
	if err := s.agent.request(ctx, http.MethodPost, "/jobs", map[string]any{"messages": history}, &job); err != nil {
		reply.Status = "FAILED"
		reply.Content = json.RawMessage(`[{"type":"text","data":{"text":"Unable to submit agent job. Please try again."}}]`)
		return AgentMessage{}, err
	}
	if job.ID == "" {
		reply.Status = "FAILED"
		return AgentMessage{}, &AgentError{502, "Agent returned an empty job ID."}
	}
	reply.jobID = job.ID
	return *reply, nil
}
func (s *ConversationService) Message(ctx context.Context, user int64, cid string, mid int) (AgentMessage, error) {
	c, err := s.owned(user, cid)
	if err != nil {
		return AgentMessage{}, err
	}
	// Hold the conversation lock while fetching: terminal Python results are consumed once.
	c.Lock()
	defer c.Unlock()
	if mid < 1 || mid > len(c.Messages) {
		return AgentMessage{}, &AgentError{404, "Message not found."}
	}
	message := &c.Messages[mid-1]
	if message.Status == "PENDING" {
		var job agentJob
		if err := s.agent.request(ctx, http.MethodGet, "/jobs/"+url.PathEscape(message.jobID), nil, &job); err != nil {
			return AgentMessage{}, err
		}
		if job.Status == "COMPLETED" || job.Status == "FAILED" {
			message.Status = job.Status
			message.Content = job.Content
			message.jobID = ""
		}
	}
	return *message, nil
}

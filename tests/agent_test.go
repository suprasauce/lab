package tests

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"optionsbacktest/controller"
	"optionsbacktest/service"
)

func agentServer(t *testing.T, upstream http.HandlerFunc) *httptest.Server {
	t.Helper()
	python := httptest.NewServer(upstream)
	t.Cleanup(python.Close)
	store := service.NewConversationService(service.NewAgentClient(python.URL))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := gin.New()
	router.POST("/api/conversations", func(c *gin.Context) { controller.CreateConversation(c, store, logger) })
	router.GET("/api/conversations", func(c *gin.Context) { controller.ListConversations(c, store) })
	router.GET("/api/conversations/:cid", func(c *gin.Context) { controller.GetConversation(c, store, logger) })
	router.POST("/api/conversations/:cid/messages", func(c *gin.Context) { controller.CreateConversationMessage(c, store, logger) })
	router.GET("/api/conversations/:cid/messages/:mid", func(c *gin.Context) { controller.GetConversationMessage(c, store, logger) })
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server
}
func agentRequest(t *testing.T, server *httptest.Server, method, path, body, user string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, server.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		req.Header.Set("X-User-ID", user)
	}
	response, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(data)
}
func createChat(t *testing.T, s *httptest.Server) string {
	t.Helper()
	status, body := agentRequest(t, s, "POST", "/api/conversations", "", "2")
	if status != 201 {
		t.Fatal(status, body)
	}
	var c struct {
		ID string `json:"id"`
	}
	json.Unmarshal([]byte(body), &c)
	return "/api/conversations/" + c.ID
}
func TestConversationsStayInGoAndEnforceOwnership(t *testing.T) {
	s := agentServer(t, func(http.ResponseWriter, *http.Request) { t.Error("conversation CRUD must not contact Python") })
	path := createChat(t, s)
	for _, endpoint := range []string{path, path + "/messages/2"} {
		status, _ := agentRequest(t, s, "GET", endpoint, "", "3")
		if status != 404 {
			t.Fatal(status)
		}
	}
	status, body := agentRequest(t, s, "GET", "/api/conversations", "", "3")
	if status != 200 || !strings.Contains(body, `"conversations":[]`) {
		t.Fatal(status, body)
	}
	status, body = agentRequest(t, s, "GET", path, "", "2")
	if status != 200 || !strings.Contains(body, `"messages":[]`) {
		t.Fatal(status, body)
	}
	status, _ = agentRequest(t, s, "POST", path+"/messages", `{"content":"x"}`, "3")
	if status != 404 {
		t.Fatal(status)
	}
}
func TestMessagePollingFetchesOnceAndKeepsHistory(t *testing.T) {
	var gets atomic.Int32
	var submits atomic.Int32
	s := agentServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			submits.Add(1)
			if r.URL.Path != "/jobs" {
				t.Error(r.URL.Path)
			}
			var body struct {
				Messages []service.AgentMessage `json:"messages"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			if len(body.Messages) == 0 || body.Messages[len(body.Messages)-1].Role != "user" {
				t.Error("missing current prompt")
			}
			if submits.Load() == 2 && len(body.Messages) != 3 {
				t.Error("missing history")
			}
			w.WriteHeader(202)
			io.WriteString(w, `{"id":"job1"}`)
			return
		}
		if r.URL.Path != "/jobs/job1" {
			t.Error(r.URL.Path)
		}
		if gets.Add(1) == 1 {
			io.WriteString(w, `{"id":"job1","status":"PENDING","content":[]}`)
		} else {
			io.WriteString(w, `{"id":"job1","status":"COMPLETED","content":[{"type":"text","data":{"text":"Ready"}}]}`)
		}
	})
	path := createChat(t, s)
	status, body := agentRequest(t, s, "POST", path+"/messages", `{"content":"Short call"}`, "2")
	if status != 202 || strings.Contains(body, "job1") {
		t.Fatal(status, body)
	}
	if submits.Load() != 1 || gets.Load() != 0 {
		t.Fatal("unexpected background polling")
	}
	status, _ = agentRequest(t, s, "POST", path+"/messages", `{"content":"overlap"}`, "2")
	if status != 409 {
		t.Fatal(status)
	}
	status, body = agentRequest(t, s, "GET", path+"/messages/2", "", "2")
	if status != 200 || !strings.Contains(body, "PENDING") {
		t.Fatal(status, body)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, body := agentRequest(t, s, "GET", path+"/messages/2", "", "2")
			if status != 200 || !strings.Contains(body, "COMPLETED") {
				t.Error(status, body)
			}
		}()
	}
	wg.Wait()
	if gets.Load() != 2 {
		t.Fatal("completed job fetched more than once", gets.Load())
	}
	status, _ = agentRequest(t, s, "POST", path+"/messages", `{"content":"Change entry"}`, "2")
	if status != 202 {
		t.Fatal(status)
	}
}
func TestAgentFailureAndInputValidation(t *testing.T) {
	s := agentServer(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500); io.WriteString(w, "private detail") })
	path := createChat(t, s)
	for _, body := range []string{`{`, `{"content":" "}`} {
		status, _ := agentRequest(t, s, "POST", path+"/messages", body, "2")
		if status != 400 {
			t.Fatal(status)
		}
	}
	status, _ := agentRequest(t, s, "GET", path, "", "")
	if status != 401 {
		t.Fatal(status)
	}
	status, body := agentRequest(t, s, "POST", path+"/messages", `{"content":"x"}`, "2")
	if status != 502 || strings.Contains(body, "private") {
		t.Fatal(status, body)
	}
	status, body = agentRequest(t, s, "GET", path+"/messages/2", "", "2")
	if status != 200 || !strings.Contains(body, "FAILED") {
		t.Fatal(status, body)
	}
}
func TestPollingFailureKeepsJobPending(t *testing.T) {
	var calls int
	s := agentServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			w.WriteHeader(202)
			io.WriteString(w, `{"id":"j"}`)
			return
		}
		calls++
		if calls == 1 {
			w.WriteHeader(503)
			return
		}
		io.WriteString(w, `{"id":"j","status":"FAILED","content":[{"type":"text","data":{"text":"Generation failed"}}]}`)
	})
	path := createChat(t, s)
	agentRequest(t, s, "POST", path+"/messages", `{"content":"x"}`, "2")
	status, _ := agentRequest(t, s, "GET", path+"/messages/2", "", "2")
	if status != 502 {
		t.Fatal(status)
	}
	status, body := agentRequest(t, s, "GET", path+"/messages/2", "", "2")
	if status != 200 || !strings.Contains(body, "FAILED") {
		t.Fatal(status, body)
	}
}
func TestAgentClientPropagatesCancellation(t *testing.T) {
	store := service.NewConversationService(service.NewAgentClient("http://localhost:1"))
	c, _ := store.Create(2)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := store.Submit(ctx, 2, c.ID, "test")
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

package main

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	ttlcache "github.com/jellydator/ttlcache/v3"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const (
	// SessionTTLSeconds defines how long session data persists (42 minutes = 2520 seconds)
	SessionTTLSeconds = 2520
)

// SessionStore holds session-specific counter data
type SessionStore struct {
	mu    sync.Mutex
	cache *ttlcache.Cache[string, int]
}

// NewSessionStore creates a new session store with TTL cache
func NewSessionStore() *SessionStore {
	cache := ttlcache.New[string, int](
		ttlcache.WithTTL[string, int](SessionTTLSeconds * time.Second),
	)
	go cache.Start() // Start automatic cleanup
	return &SessionStore{cache: cache}
}

var store = NewSessionStore()

// getPtr retrieves or initializes the counter value for a session
func (s *SessionStore) getPtr(sessionID string, ctx context.Context) int {
	item := s.cache.Get(sessionID)
	if item == nil {
		return 0
	}
	return item.Value()
}

func (s *SessionStore) set(sessionID string, val int) {
	s.cache.Set(sessionID, val, ttlcache.DefaultTTL)
}

// Add atomically adds delta to the counter for the given session
// and returns the new value. This method is thread-safe.
func (s *SessionStore) Add(sessionID string, delta int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	item := s.cache.Get(sessionID)
	current := 0
	if item != nil {
		current = item.Value()
	}
	newVal := current + delta
	s.cache.Set(sessionID, newVal, ttlcache.DefaultTTL)
	return newVal
}

func main() {
	mcpServer := server.NewMCPServer("session-counter-server", "1.0.0")

	// GET tool
	mcpServer.AddTool(mcp.NewTool("get_counter",
		mcp.WithDescription("Get the current value of your session counter"),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		session := server.ClientSessionFromContext(ctx)
		if session == nil {
			return nil, fmt.Errorf("no client session found in context")
		}
		sID := session.SessionID()
		val := store.getPtr(sID, ctx)
		return mcp.NewToolResultText(fmt.Sprintf("Current value: %d", val)), nil
	})

	// INC tool
	mcpServer.AddTool(mcp.NewTool("inc_counter",
		mcp.WithDescription("Increment the counter by 1"),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		session := server.ClientSessionFromContext(ctx)
		if session == nil {
			return nil, fmt.Errorf("no client session found in context")
		}
		sID := session.SessionID()
		val := store.Add(sID, 1)
		return mcp.NewToolResultText(fmt.Sprintf("Incremented to: %d", val)), nil
	})

	// DEC tool
	mcpServer.AddTool(mcp.NewTool("dec_counter",
		mcp.WithDescription("Decrement the counter by 1"),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		session := server.ClientSessionFromContext(ctx)
		if session == nil {
			return nil, fmt.Errorf("no client session found in context")
		}
		sID := session.SessionID()
		val := store.Add(sID, -1)
		return mcp.NewToolResultText(fmt.Sprintf("Decremented to: %d", val)), nil
	})

	// SET tool
	mcpServer.AddTool(mcp.NewTool("set_counter",
		mcp.WithDescription("Set the counter to a specific value"),
		mcp.WithNumber("value", mcp.Required(), mcp.Description("New value")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		session := server.ClientSessionFromContext(ctx)
		if session == nil {
			return nil, fmt.Errorf("no client session found in context")
		}
		sID := session.SessionID()
		newVal := request.GetInt("value", 0)
		store.set(sID, newVal)
		return mcp.NewToolResultText(fmt.Sprintf("Set to: %d", newVal)), nil
	})

	// Start HTTP server with SSE support
	httpServer := server.NewStreamableHTTPServer(mcpServer)
	log.Println("Counter Server started on :8080")
	if err := httpServer.Start(":8080"); err != nil {
		log.Fatal(err)
	}
}
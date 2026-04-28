package main

import (
    "context"
    "fmt"
    "log"
    "sync"

    "github.com/mark3labs/mcp-go/mcp"
    "github.com/mark3labs/mcp-go/server"
)

// SessionStore holds session-specific counter data
type SessionStore struct {
    sync.RWMutex
    data map[string]int
}

var store = &SessionStore{
     data: make(map[string]int),
}

// getPtr retrieves or initializes the counter value for a session
func (s *SessionStore) getPtr(sessionID string, ctx context.Context) int {
    s.Lock()
    defer s.Unlock()

    val, exists := s.data[sessionID]
    if !exists {
	// Initialize and start cleanup routine
	s.data[sessionID] = 0
	go func() {
	    <-ctx.Done() // Wait until session context is done
	    s.Lock()
	    delete(s.data, sessionID)
	    s.Unlock()
	    log.Printf("Cleanup: session %s removed from memory", sessionID)
	}()
    }
    return val
}

func (s *SessionStore) set(sessionID string, val int) {
    s.Lock()
    defer s.Unlock()
    s.data[sessionID] = val
}

func main() {
    mcpServer := server.NewMCPServer("session-counter-server", "1.0.0")

    // GET tool
    mcpServer.AddTool(mcp.NewTool("get_counter",
	mcp.WithDescription("Get the current value of your session counter"),
    ), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	sID := server.ClientSessionFromContext(ctx).SessionID()
	val := store.getPtr(sID, ctx)
	return mcp.NewToolResultText(fmt.Sprintf("Current value: %d", val)), nil
    })

    // INC tool
    mcpServer.AddTool(mcp.NewTool("inc_counter",
	mcp.WithDescription("Increment the counter by 1"),
    ), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	sID := server.ClientSessionFromContext(ctx).SessionID()
	val := store.getPtr(sID, ctx) + 1
	store.set(sID, val)
	return mcp.NewToolResultText(fmt.Sprintf("Incremented to: %d", val)), nil
    })

    // DEC tool
    mcpServer.AddTool(mcp.NewTool("dec_counter",
	mcp.WithDescription("Decrement the counter by 1"),
    ), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	sID := server.ClientSessionFromContext(ctx).SessionID()
	val := store.getPtr(sID, ctx) - 1
	store.set(sID, val)
	return mcp.NewToolResultText(fmt.Sprintf("Decremented to: %d", val)), nil
    })

    // SET tool
    mcpServer.AddTool(mcp.NewTool("set_counter",
	mcp.WithDescription("Set the counter to a specific value"),
	mcp.WithNumber("value", mcp.Required(), mcp.Description("New value")),
    ), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	sID := server.ClientSessionFromContext(ctx).SessionID()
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
package main

import (
    "context"
    "fmt"
    "log"
    "sync"

    "github.com/mark3labs/mcp-go/mcp"
    "github.com/mark3labs/mcp-go/server"
)

// 1. Наше хранилище сессионных данных
type SessionStore struct {
    sync.RWMutex
    data map[string]int
}

var store = &SessionStore{
    data: make(map[string]int),
}

// Помощник для получения/инициализации значения
func (s *SessionStore) getPtr(sessionID string, ctx context.Context) int {
    s.Lock()
    defer s.Unlock()

    val, exists := s.data[sessionID]
    if !exists {
	// Инициализируем и запускаем самоочистку
	s.data[sessionID] = 0
	go func() {
	    <-ctx.Done() // Ждем, пока транспорт закроет сессию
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

    // Инструмент GET
    mcpServer.AddTool(mcp.NewTool("get_counter",
	mcp.WithDescription("Get the current value of your session counter"),
    ), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	sID := server.ClientSessionFromContext(ctx).ID()
	val := store.getPtr(sID, ctx)
	return mcp.NewToolResultText(fmt.Sprintf("Current value: %d", val)), nil
    })

    // Инструмент INC
    mcpServer.AddTool(mcp.NewTool("inc_counter",
	mcp.WithDescription("Increment the counter by 1"),
    ), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	sID := server.ClientSessionFromContext(ctx).ID()
	val := store.getPtr(sID, ctx) + 1
	store.set(sID, val)
	return mcp.NewToolResultText(fmt.Sprintf("Incremented to: %d", val)), nil
    })

    // Инструмент DEC
    mcpServer.AddTool(mcp.NewTool("dec_counter",
	mcp.WithDescription("Decrement the counter by 1"),
    ), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	sID := server.ClientSessionFromContext(ctx).ID()
	val := store.getPtr(sID, ctx) - 1
	store.set(sID, val)
	return mcp.NewToolResultText(fmt.Sprintf("Decremented to: %d", val)), nil
    })

    // Инструмент SET
    mcpServer.AddTool(mcp.NewTool("set_counter",
	mcp.WithDescription("Set the counter to a specific value"),
	mcp.WithNumber("value", mcp.Required(), mcp.Description("New value")),
    ), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	sID := server.ClientSessionFromContext(ctx).ID()
	newVal := int(request.Arguments["value"].(float64))
	store.set(sID, newVal)
	return mcp.NewToolResultText(fmt.Sprintf("Set to: %d", newVal)), nil
    })

    // Запуск через SSE (как в вашем примере)
    httpServer := server.NewStreamableHTTPServer(mcpServer)
    log.Println("Counter Server started on :8080")
    if err := httpServer.Start(":8080"); err != nil {
	log.Fatal(err)
    }
}
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

// McpController is /api/mcp: the panel's data for an admin's AI client,
// read-only, as a Model Context Protocol server over Streamable HTTP. Each
// POST carries one JSON-RPC message and gets one JSON answer; no stream,
// no session.
type McpController struct{}

func NewMcpController() *McpController {
	return &McpController{}
}

// mcpVersions are the protocol versions spoken, newest first.
var mcpVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

const mcpMaxBody = 64 << 10

type rpcMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Name            string         `json:"name"`
		Arguments       map[string]any `json:"arguments"`
	} `json:"params"`
}

func rpcAnswer(ctx http.Context, id json.RawMessage, result any) http.Response {
	return ctx.Response().Json(http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func rpcError(ctx http.Context, id json.RawMessage, code int, message string) http.Response {
	if id == nil {
		id = json.RawMessage("null")
	}

	return ctx.Response().Json(http.StatusOK, map[string]any{
		"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message},
	})
}

// Store answers one JSON-RPC message.
func (r *McpController) Store(ctx http.Context) http.Response {
	body, err := io.ReadAll(io.LimitReader(ctx.Request().Origin().Body, mcpMaxBody+1))
	if err != nil || len(body) > mcpMaxBody {
		return rpcError(ctx, nil, -32600, "request too large")
	}
	if !json.Valid(body) {
		return rpcError(ctx, nil, -32700, "parse error")
	}
	var message rpcMessage
	if err := json.Unmarshal(body, &message); err != nil || message.Method == "" {
		return rpcError(ctx, nil, -32600, "one JSON-RPC request per POST")
	}
	// A notification (no id): nothing to answer.
	if len(message.ID) == 0 || bytes.Equal(message.ID, []byte("null")) {
		return ctx.Response().String(http.StatusAccepted, "")
	}

	switch message.Method {
	case "initialize":
		version := mcpVersions[0]
		if slices.Contains(mcpVersions, message.Params.ProtocolVersion) {
			version = message.Params.ProtocolVersion
		}
		return rpcAnswer(ctx, message.ID, map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "admin-panel", "version": support.AppVersion},
			"instructions": "Read-only lookups in the admin panel: members, teams, invoices and their payments, " +
				"mail sent, failed jobs, alerts and the audit log. Nothing here changes data.",
		})
	case "ping":
		return rpcAnswer(ctx, message.ID, map[string]any{})
	case "tools/list":
		token := ctx.Value("mcp_token").(*models.AdminMcpToken)
		return rpcAnswer(ctx, message.ID, map[string]any{"tools": services.McpTools(token.SqlAccess)})
	case "tools/call":
		return r.call(ctx, &message)
	}

	return rpcError(ctx, message.ID, -32601, "method not found")
}

func (r *McpController) call(ctx http.Context, message *rpcMessage) http.Response {
	name, args := message.Params.Name, message.Params.Arguments
	if args == nil {
		args = map[string]any{}
	}
	token := ctx.Value("mcp_token").(*models.AdminMcpToken)
	result, found, err := services.CallMcpTool(name, args, token.SqlAccess)
	if !found {
		return rpcError(ctx, message.ID, -32602, "unknown tool: "+name)
	}
	var refusal *services.McpRefusal
	if err != nil && !errors.As(err, &refusal) {
		facades.Log().Error(fmt.Sprintf("mcp tool %s: %v", name, err))
		return rpcError(ctx, message.ID, -32603, "internal error")
	}

	admin := ctx.Value("mcp_admin").(*models.Admin)
	// The arguments as given, cut short (enough for a whole query): a client
	// may send anything.
	given, _ := json.Marshal(args)
	props := map[string]any{"tool": name, "arguments": support.Truncate(string(given), 4500), "token": token.Name}
	if err := services.LogAs(ctx, "admin", &admin.ID, "admin.mcp_tool_called", "", nil, nil, props); err != nil {
		facades.Log().Error(fmt.Sprintf("activity log: %v", err))
	}

	if refusal != nil {
		return rpcAnswer(ctx, message.ID, map[string]any{
			"content": []map[string]any{{"type": "text", "text": refusal.Message}}, "isError": true,
		})
	}
	text, _ := json.MarshalIndent(result, "", "  ")

	return rpcAnswer(ctx, message.ID, map[string]any{
		"content":           []map[string]any{{"type": "text", "text": string(text)}},
		"structuredContent": result,
	})
}

// Show: no server-sent stream; clients POST each message.
func (r *McpController) Show(ctx http.Context) http.Response {
	ctx.Response().Header("Allow", "POST")

	return ctx.Response().String(http.StatusMethodNotAllowed, "")
}

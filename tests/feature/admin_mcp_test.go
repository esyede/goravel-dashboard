package feature

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"
	pgquery "github.com/wasilibs/go-pgquery"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

type AdminMcpTestSuite struct {
	tests.FeatureSuite
}

func TestAdminMcpTestSuite(t *testing.T) {
	suite.Run(t, new(AdminMcpTestSuite))
}

func (s *AdminMcpTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.T().Cleanup(func() { carbon.ClearTestNow() })
}

func (s *AdminMcpTestSuite) switchOn(on bool) {
	s.Empty(services.NewSettingsService().Update(map[string]string{services.FeatureSettingKey(services.FeatureMCP): fmt.Sprint(on)}))
}

func (s *AdminMcpTestSuite) rpc(bearer string, headers map[string]string, body string) http.Response {
	request := s.Http(s.T()).WithHeader("Content-Type", "application/json")
	if bearer != "" {
		request = request.WithHeader("Authorization", "Bearer "+bearer)
	}
	for key, value := range headers {
		request = request.WithHeader(key, value)
	}
	res, err := request.Post("/api/mcp", strings.NewReader(body))
	s.Require().Nil(err)

	return res
}

func (s *AdminMcpTestSuite) call(bearer string, id int, method string, params any) map[string]any {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	res := s.rpc(bearer, nil, string(body))
	res.AssertOk()
	var answer map[string]any
	s.Require().Nil(json.Unmarshal([]byte(s.Content(res)), &answer))

	return answer
}

func (s *AdminMcpTestSuite) TestTheEndpointIsClosedUntilTheFeatureIsOn() {
	admin := s.Admin("Root", "root@example.com")
	raw, _, err := services.CreateMcpToken(admin, "Claude", false)
	s.Require().Nil(err)
	s.rpc(raw, nil, `{"jsonrpc":"2.0","id":1,"method":"ping"}`).AssertNotFound()
	s.Get(s.AdminLogin("root@example.com"), "/admin/mcp").AssertNotFound()
	s.Get(s.AdminLogin("root@example.com"), "/admin/mcp/docs").AssertNotFound()
}

func (s *AdminMcpTestSuite) TestAdminsMintAndRevokeTheirTokens() {
	s.switchOn(true)
	s.Admin("Root", "root@example.com")
	cookie := s.AdminLogin("root@example.com")
	s.PostForm(cookie, "/admin/mcp", "name=+++").AssertFound()
	tokens, _ := facades.Orm().Query().Model(&models.AdminMcpToken{}).Count()
	s.Zero(tokens, "a blank name is refused")
	s.PostForm(cookie, "/admin/mcp", "name=Claude+on+my+laptop").AssertFound()

	page := s.Content(s.Get(cookie, "/admin/mcp"))
	s.Contains(page, "Claude on my laptop")
	s.Contains(page, "/admin/mcp/docs")
	docs := s.Get(cookie, "/admin/mcp/docs")
	docs.AssertOk()
	s.Contains(s.Content(docs), "Bearer $MCP_TOKEN")
	s.Contains(s.Content(docs), "find_users")
	s.Contains(page, "claude mcp add --transport http")
	raw := regexp.MustCompile(`mcp_[0-9a-f]{64}`).FindString(page)
	s.Require().NotEmpty(raw, "the raw token is shown once")
	s.NotContains(s.Content(s.Get(cookie, "/admin/mcp")), raw)

	var token models.AdminMcpToken
	s.Require().Nil(facades.Orm().Query().First(&token))
	days := carbon.Now().DiffInDays(token.ExpiresAt.Carbon)
	s.True(days >= 89 && days <= 90, "lasts mcp.token_days")
	s.rpc(raw, nil, `{"jsonrpc":"2.0","id":1,"method":"ping"}`).AssertOk()

	s.Admin("Other", "other@example.com")
	other, err := s.Http(s.T()).WithCookie(s.AdminLogin("other@example.com")).Delete("/admin/mcp/"+itoaID(token.ID), nil)
	s.Require().Nil(err)
	other.AssertNotFound()

	res, err := s.Http(s.T()).WithCookie(cookie).Delete("/admin/mcp/"+itoaID(token.ID), nil)
	s.Require().Nil(err)
	res.AssertFound()
	s.rpc(raw, nil, `{"jsonrpc":"2.0","id":2,"method":"ping"}`).AssertUnauthorized()

	for _, action := range []string{"admin.mcp_token_created", "admin.mcp_token_revoked"} {
		count, _ := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", action).Count()
		s.Equal(int64(1), count, action)
	}
}

func (s *AdminMcpTestSuite) TestAnAiClientReadsThePanelAndChangesNothing() {
	s.switchOn(true)
	admin := s.Admin("Root", "root@example.com")
	raw, _, err := services.CreateMcpToken(admin, "Claude", false)
	s.Require().Nil(err)
	user := s.User("Taylor", "taylor@example.com")
	team := models.Team{Name: "Acme", OwnerID: user.ID}
	s.Require().Nil(facades.Orm().Query().Create(&team))
	invoice := models.Invoice{Number: "INV-202612-0001", TeamID: &team.ID, PlanID: 1, PlanName: "Pro", Period: "monthly", Kind: "new", Status: "unpaid", Amount: 50000}
	s.Require().Nil(facades.Orm().Query().Create(&invoice))
	ip, payload := "203.0.113.7", `{"secret":"raw body"}`
	s.Require().Nil(facades.Orm().Query().Create(&models.PaymentEvent{Gateway: "tripay", Source: "callback", InvoiceID: &invoice.ID, Outcome: "signature", IP: &ip, Payload: &payload}))

	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	missing := s.rpc("", nil, ping)
	missing.AssertUnauthorized()
	missing.AssertHeader("WWW-Authenticate", "Bearer")
	s.rpc(raw, map[string]string{"Origin": "https://evil.example"}, ping).AssertForbidden()

	init := s.call(raw, 1, "initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}})
	s.Equal("2025-03-26", init["result"].(map[string]any)["protocolVersion"])
	s.rpc(raw, nil, `{"jsonrpc":"2.0","method":"notifications/initialized"}`).AssertStatus(202)

	var names []string
	for _, tool := range s.call(raw, 2, "tools/list", map[string]any{})["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	s.Equal([]string{"find_users", "team", "invoice", "mail_history", "failed_jobs", "recent_alerts", "activity_log"}, names)

	content := func(answer map[string]any) map[string]any {
		return answer["result"].(map[string]any)["structuredContent"].(map[string]any)
	}
	found := content(s.call(raw, 3, "tools/call", map[string]any{"name": "find_users", "arguments": map[string]any{"query": "taylor"}}))
	first := found["users"].([]any)[0].(map[string]any)
	s.Equal("taylor@example.com", first["email"])
	s.Equal("active", first["status"])

	answer := s.call(raw, 4, "tools/call", map[string]any{"name": "invoice", "arguments": map[string]any{"number": "INV-202612-0001"}})
	bill := content(answer)
	s.Equal("unpaid", bill["invoice"].(map[string]any)["status"])
	event := bill["payment_events"].([]any)[0].(map[string]any)
	s.Equal("signature", event["outcome"])
	s.Equal("203.0.113.x", event["ip"])
	encoded, _ := json.Marshal(answer)
	s.NotContains(string(encoded), "raw body")

	teamView := content(s.call(raw, 5, "tools/call", map[string]any{"name": "team", "arguments": map[string]any{"team_id": team.ID}}))
	s.Equal("taylor@example.com", teamView["team"].(map[string]any)["owner"])
	s.Equal("INV-202612-0001", teamView["invoices"].([]any)[0].(map[string]any)["number"])

	short := s.call(raw, 6, "tools/call", map[string]any{"name": "find_users", "arguments": map[string]any{"query": "t"}})
	s.Equal(true, short["result"].(map[string]any)["isError"])
	unknown := s.call(raw, 7, "tools/call", map[string]any{"name": "delete_user", "arguments": map[string]any{}})
	s.Equal(float64(-32602), unknown["error"].(map[string]any)["code"])
	other := s.call(raw, 8, "resources/list", map[string]any{})
	s.Equal(float64(-32601), other["error"].(map[string]any)["code"])

	calls, _ := facades.Orm().Query().Model(&models.ActivityLog{}).Where("action", "admin.mcp_tool_called").Where("actor_type", "admin").Where("actor_id", admin.ID).Count()
	s.Equal(int64(4), calls)

	// An address kept in an entry's details is masked like the entry's own.
	s.Require().Nil(facades.Orm().Query().Create(&models.ActivityLog{ActorType: "user", ActorID: &team.OwnerID, TeamID: &team.ID,
		Action: "device.revoked_by_email", Category: "device", Properties: models.JSON(`{"ip":"198.51.100.9"}`)}))
	audit := content(s.call(raw, 9, "tools/call", map[string]any{"name": "activity_log", "arguments": map[string]any{"team_id": team.ID}}))
	s.Equal("198.51.100.x", audit["entries"].([]any)[0].(map[string]any)["properties"].(map[string]any)["ip"])

	// Expired, or the admin suspended: the token no longer works.
	carbon.SetTestNow(carbon.Now().AddDays(91))
	s.rpc(raw, nil, ping).AssertUnauthorized()
	carbon.ClearTestNow()
	_, err = facades.Orm().Query().Model(&models.Admin{}).Where("id", admin.ID).Update("suspended_at", carbon.NewDateTime(carbon.Now()))
	s.Require().Nil(err)
	s.rpc(raw, nil, ping).AssertUnauthorized()
}

func (s *AdminMcpTestSuite) TestOnlyATokenAllowedSQLQueriesTheDatabaseAndSeesNoSecrets() {
	if facades.Config().GetString("database.default") == "postgres" {
		// The parser compiles its WebAssembly on first use: under -race that
		// alone can outlast http.request_timeout.
		_, err := pgquery.ParseToJSON("SELECT 1")
		s.Require().Nil(err)
	}
	s.switchOn(true)
	admin := s.Admin("Root", "root@example.com")
	toolNames := func(bearer string) []string {
		var names []string
		for _, tool := range s.call(bearer, 1, "tools/list", map[string]any{})["result"].(map[string]any)["tools"].([]any) {
			names = append(names, tool.(map[string]any)["name"].(string))
		}
		return names
	}
	sql := func(bearer, query string, limit int) map[string]any {
		args := map[string]any{"sql": query}
		if limit > 0 {
			args["limit"] = limit
		}
		return s.call(bearer, 1, "tools/call", map[string]any{"name": "sql_query", "arguments": args})
	}

	plain, _, err := services.CreateMcpToken(admin, "Lookups", false)
	s.Require().Nil(err)
	s.NotContains(toolNames(plain), "sql_query")
	s.Equal(float64(-32602), sql(plain, "SELECT id FROM users", 0)["error"].(map[string]any)["code"])

	cookie := s.AdminLogin("root@example.com")
	s.PostForm(cookie, "/admin/mcp", "name=Analyst&sql_access=true").AssertFound()
	s.Contains(s.Content(s.Get(cookie, "/admin/mcp")), "data-mcp-sql")
	raw, _, err := services.CreateMcpToken(admin, "Analyst", true)
	s.Require().Nil(err)
	s.Contains(toolNames(raw), "sql_query")
	s.Contains(toolNames(raw), "describe_tables")

	user := s.User("Taylor Otwell", "taylor@example.com")
	s.Require().Nil(facades.Orm().Query().Create(&models.Team{Name: "Acme", OwnerID: user.ID}))

	found := sql(raw, "SELECT u.id, u.name, u.email, u.created_at, t.name AS team_name, count(*) AS teams "+
		"FROM users u JOIN teams t ON t.owner_id = u.id GROUP BY u.id, u.name, u.email, u.created_at, t.name", 0)
	result := found["result"].(map[string]any)["structuredContent"].(map[string]any)
	s.Equal([]any{"id", "name", "email", "created_at", "team_name", "teams"}, result["columns"])
	row := result["rows"].([]any)[0].([]any)
	s.Equal(float64(user.ID), row[0])
	s.Equal("T*** O***", row[1])
	s.Equal("t***@example.com", row[2])
	s.IsType("", row[3], "a time reads as text")
	s.Equal("A***", row[4])
	s.Equal(float64(1), row[5])

	tokens := sql(raw, "SELECT * FROM admin_mcp_tokens ORDER BY id", 0)
	result = tokens["result"].(map[string]any)["structuredContent"].(map[string]any)
	column := -1
	for i, name := range result["columns"].([]any) {
		if name == "token_hash" {
			column = i
		}
	}
	s.Require().GreaterOrEqual(column, 0, "token_hash listed")
	s.Equal("[hidden]", result["rows"].([]any)[0].([]any)[column])
	encoded, _ := json.Marshal(tokens)
	s.NotContains(string(encoded), support.HashToken(raw), "no token hash")

	for _, refused := range []string{
		"SELECT token_hash FROM admin_mcp_tokens",
		"SELECT * FROM sessions",
		"DELETE FROM users",
		"SELECT id FROM users; DELETE FROM users",
		"SELECT no_such_column FROM users",
		"SELECT upper(name) FROM users",
	} {
		s.Equal(true, sql(raw, refused, 0)["result"].(map[string]any)["isError"], refused)
	}
	users, _ := facades.Orm().Query().Model(&models.User{}).Count()
	s.Equal(int64(1), users)

	limited := sql(raw, "SELECT id FROM admin_mcp_tokens", 1)["result"].(map[string]any)["structuredContent"].(map[string]any)
	s.Equal(float64(1), limited["row_count"])
	s.Equal(true, limited["truncated"])

	schema := s.call(raw, 1, "tools/call", map[string]any{"name": "describe_tables", "arguments": map[string]any{}})
	tables := schema["result"].(map[string]any)["structuredContent"].(map[string]any)["tables"].(map[string]any)
	s.NotContains(tables, "sessions")
	s.NotContains(tables, "cache")
	described, _ := json.Marshal(tables["users"])
	s.Contains(string(described), "totp_secret")
	s.Contains(string(described), "(hidden)")
	s.Contains(string(described), "(masked)")
}

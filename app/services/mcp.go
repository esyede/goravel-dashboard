package services

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// The read-only tools an AI client calls over MCP (/api/mcp): what an
// operator looks up when a member writes in. Every tool only reads, caps
// its rows, and leaves out secrets: tokens, sign-in links, payment codes,
// raw gateway bodies; IP addresses are masked.

// McpRefusal is a tool input that could not be used; the client sees it.
type McpRefusal struct{ Message string }

func (e *McpRefusal) Error() string { return e.Message }

func refuse(format string, args ...any) (any, error) {
	return nil, &McpRefusal{Message: fmt.Sprintf(format, args...)}
}

type mcpTool struct {
	name, description string
	properties        map[string]any
	required          []string
	run               func(args map[string]any) (any, error)
}

func mcpInt(description string) map[string]any {
	return map[string]any{"type": "integer", "description": description}
}

func mcpText(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

var mcpTools = []mcpTool{
	{"find_users", "Members whose email or name contains the query (up to 10): status, verification, last sign-in, teams.",
		map[string]any{"query": mcpText("Part of an email address or a name, at least 2 characters.")}, []string{"query"}, mcpFindUsers},
	{"team", "A team: owner, members (up to 50), subscription and its 10 latest invoices.",
		map[string]any{"team_id": mcpInt("The team's id.")}, []string{"team_id"}, mcpTeam},
	{"invoice", "An invoice by number (or id) with every gateway event about its payment.",
		map[string]any{"number": mcpText("The invoice number, such as INV-202612-0001, or its id.")}, []string{"number"}, mcpInvoice},
	{"mail_history", "The mail sent to an address, newest first, and what became of each.",
		map[string]any{"email": mcpText("The recipient's address."), "limit": mcpInt("At most 50; 20 by default.")}, []string{"email"}, mcpMailHistory},
	{"failed_jobs", "Background jobs that failed for good, newest first, and how many jobs wait on the queue.",
		map[string]any{"limit": mcpInt("At most 20; 10 by default.")}, []string{}, mcpFailedJobs},
	{"recent_alerts", "The alerts sent to the admins lately (failing jobs, a stuck queue, refused payments).",
		map[string]any{"hours": mcpInt("How far back, at most 168; 24 by default.")}, []string{}, mcpRecentAlerts},
	{"activity_log", "Audit entries, newest first, by member, team or action.",
		map[string]any{
			"user_id": mcpInt("Entries by this member."),
			"team_id": mcpInt("Entries about this team."),
			"action":  mcpText("Actions starting with this, such as auth. or billing."),
			"limit":   mcpInt("At most 50; 20 by default."),
		}, []string{}, mcpActivityLog},
}

// mcpSQLTools are listed and run only for a token allowed to run SQL.
var mcpSQLTools = []mcpTool{
	{"describe_tables", "Every table the SQL tool can read, with its columns and types; columns marked hidden or " +
		"masked come back that way.", map[string]any{}, []string{}, McpDescribeTables},
	{"sql_query", "Runs one read-only SELECT (CTEs, joins and aggregates allowed) and returns its rows. Secret " +
		"columns (token hashes, 2FA secrets, payloads, payment codes) and the sessions and cache tables cannot be " +
		"named; in results, secrets read [hidden] and names, email addresses, phone numbers and IP addresses are " +
		"masked (plans and channels: use their code); a name, phone, email or IP column must keep such an " +
		"alias (lower(name) AS name). Only common functions; no comments or variables. Runs within 5 seconds.",
		map[string]any{
			"sql":   mcpText("The SELECT statement, written for the panel's database."),
			"limit": mcpInt("At most 500 rows; 100 by default."),
		}, []string{"sql"}, McpSQLQuery},
}

func availableMcpTools(sql bool) []mcpTool {
	if !sql {
		return mcpTools
	}

	return append(slices.Clone(mcpTools), mcpSQLTools...)
}

// McpTools is the tool list `tools/list` answers with; the SQL tools only
// for a token allowed to run SQL.
func McpTools(sql bool) []map[string]any {
	tools := make([]map[string]any, 0, len(mcpTools)+len(mcpSQLTools))
	for _, tool := range availableMcpTools(sql) {
		tools = append(tools, map[string]any{
			"name":        tool.name,
			"description": tool.description,
			"inputSchema": map[string]any{"type": "object", "properties": tool.properties, "required": tool.required},
			"annotations": map[string]any{"readOnlyHint": true, "openWorldHint": false},
		})
	}

	return tools
}

// CallMcpTool runs a tool; found is false when there is no tool by that
// name, or it is a SQL tool and sql is off. A *McpRefusal error is the
// client's to read; any other is ours.
func CallMcpTool(name string, args map[string]any, sql bool) (result any, found bool, err error) {
	for _, tool := range availableMcpTools(sql) {
		if tool.name == name {
			result, err = tool.run(args)
			return result, true, err
		}
	}

	return nil, false, nil
}

// MaskIP keeps the network and drops the host: enough to tell places apart.
func MaskIP(ip string) string {
	if i := strings.LastIndex(ip, "."); i > 0 {
		return ip[:i] + ".x"
	}
	groups := strings.Split(ip, ":")
	if len(groups) < 3 {
		return ""
	}

	return strings.Join(groups[:3], ":") + ":…"
}

func argUint(args map[string]any, key string) (uint, bool) {
	switch value := args[key].(type) {
	case float64:
		if value >= 0 && value == float64(uint(value)) {
			return uint(value), true
		}
	case json.Number:
		if n, err := strconv.ParseUint(string(value), 10, 64); err == nil {
			return uint(n), true
		}
	}

	return 0, false
}

func argText(args map[string]any, key string) string {
	value, _ := args[key].(string)

	return strings.TrimSpace(value)
}

func argLimit(args map[string]any, fallback, most int) int {
	n, ok := argUint(args, "limit")
	if !ok {
		return fallback
	}

	return min(max(int(n), 1), most)
}

func mcpFindUsers(args map[string]any) (any, error) {
	query := argText(args, "query")
	if len([]rune(query)) < 2 {
		return refuse("query needs at least 2 characters")
	}
	like := "%" + support.EscapeLike(query) + "%"
	var users []models.User
	if err := facades.Orm().Query().
		Where("LOWER(email) LIKE LOWER(?) ESCAPE '!' OR LOWER(name) LIKE LOWER(?) ESCAPE '!'", like, like).
		OrderBy("id").Limit(10).Find(&users); err != nil {
		return nil, err
	}
	found := []map[string]any{}
	for _, user := range users {
		var memberships []models.TeamUser
		_ = facades.Orm().Query().Where("user_id", user.ID).Find(&memberships)
		teams := []map[string]any{}
		for _, m := range memberships {
			var team models.Team
			if err := facades.Orm().Query().Where("id", m.TeamID).First(&team); err == nil && team.ID != 0 {
				teams = append(teams, map[string]any{"id": team.ID, "name": team.Name, "role": m.Role})
			}
		}
		status := "active"
		if user.SuspendedAt != nil {
			status = "suspended"
		}
		found = append(found, map[string]any{
			"id": user.ID, "name": user.Name, "email": user.Email, "status": status,
			"email_verified_at": user.EmailVerifiedAt, "last_login_at": user.LastLoginAt,
			"two_factor": user.TOTPConfirmedAt != nil, "teams": teams,
		})
	}

	return map[string]any{"users": found}, nil
}

func mcpInvoiceRow(invoice *models.Invoice) map[string]any {
	return map[string]any{
		"id": invoice.ID, "number": invoice.Number, "team_id": invoice.TeamID, "plan": invoice.PlanName,
		"period": invoice.Period, "kind": invoice.Kind, "status": invoice.Status, "amount": invoice.Amount,
		"fee": invoice.FeeCustomer, "total": invoice.TotalAmount, "due_at": invoice.DueAt,
		"paid_at": invoice.PaidAt, "gateway": invoice.Gateway, "gateway_status": invoice.GatewayStatus,
		"payment_method": invoice.PaymentMethod, "created_at": invoice.CreatedAt,
	}
}

func mcpTeam(args map[string]any) (any, error) {
	id, ok := argUint(args, "team_id")
	if !ok {
		return refuse("team_id must be a number")
	}
	var team models.Team
	if err := facades.Orm().Query().Where("id", id).First(&team); err != nil || team.ID == 0 {
		return refuse("no team %d", id)
	}
	var memberships []models.TeamUser
	if err := facades.Orm().Query().Where("team_id", team.ID).OrderBy("id").Limit(50).Find(&memberships); err != nil {
		return nil, err
	}
	members := []map[string]any{}
	for _, m := range memberships {
		var user models.User
		if err := facades.Orm().Query().Where("id", m.UserID).First(&user); err == nil && user.ID != 0 {
			members = append(members, map[string]any{"user_id": user.ID, "email": user.Email, "role": m.Role, "joined_at": m.CreatedAt})
		}
	}
	var owner *string
	var ownerUser models.User
	if err := facades.Orm().Query().Where("id", team.OwnerID).First(&ownerUser); err == nil && ownerUser.ID != 0 {
		owner = &ownerUser.Email
	}
	var subscription any
	var sub models.Subscription
	if err := facades.Orm().Query().Where("team_id", team.ID).First(&sub); err == nil && sub.ID != 0 {
		var plan models.Plan
		_ = facades.Orm().Query().Where("id", sub.PlanID).First(&plan)
		subscription = map[string]any{
			"plan": plan.Name, "period": sub.Period, "starts_at": sub.StartsAt, "ends_at": sub.EndsAt,
			"cancel_at_period_end": sub.CancelAtPeriodEnd, "canceled_at": sub.CanceledAt,
		}
	}
	var invoices []models.Invoice
	if err := facades.Orm().Query().Where("team_id", team.ID).OrderByDesc("id").Limit(10).Find(&invoices); err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for i := range invoices {
		rows = append(rows, mcpInvoiceRow(&invoices[i]))
	}

	return map[string]any{
		"team":    map[string]any{"id": team.ID, "name": team.Name, "owner": owner, "created_at": team.CreatedAt},
		"members": members, "subscription": subscription, "invoices": rows,
	}, nil
}

func mcpInvoice(args map[string]any) (any, error) {
	number := argText(args, "number")
	var invoice models.Invoice
	_ = facades.Orm().Query().Where("number", number).First(&invoice)
	if invoice.ID == 0 {
		if id, err := strconv.ParseUint(number, 10, 64); err == nil {
			_ = facades.Orm().Query().Where("id", id).First(&invoice)
		}
	}
	if invoice.ID == 0 {
		return refuse("no invoice %s", number)
	}
	var events []models.PaymentEvent
	if err := facades.Orm().Query().Where("invoice_id", invoice.ID).OrderBy("id").Limit(50).Find(&events); err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, event := range events {
		var ip *string
		if event.IP != nil {
			masked := MaskIP(*event.IP)
			ip = &masked
		}
		rows = append(rows, map[string]any{
			"at": event.CreatedAt, "source": event.Source, "gateway": event.Gateway, "status": event.Status,
			"outcome": event.Outcome, "total_amount": event.TotalAmount, "message": event.Message, "ip": ip,
		})
	}

	return map[string]any{"invoice": mcpInvoiceRow(&invoice), "payment_events": rows}, nil
}

func mcpMailHistory(args map[string]any) (any, error) {
	email := strings.ToLower(argText(args, "email"))
	if !strings.Contains(email, "@") {
		return refuse("email must be an address")
	}
	var mails []models.MailLog
	if err := facades.Orm().Query().Where("recipient", email).OrderByDesc("id").Limit(argLimit(args, 20, 50)).Find(&mails); err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, mail := range mails {
		rows = append(rows, map[string]any{
			"template": mail.Template, "subject": mail.Subject, "status": mail.Status, "attempts": mail.Attempts,
			"error": mail.Error, "queued_at": mail.CreatedAt, "sent_at": mail.SentAt,
		})
	}

	return map[string]any{"email": email, "suppressed": NewMailSuppressionService().Suppressed(email), "mails": rows}, nil
}

func mcpFailedJobs(args map[string]any) (any, error) {
	var jobs []FailedJob
	if err := facades.Orm().Query().Table(failedJobsTable()).OrderByDesc("id").Limit(argLimit(args, 10, 20)).Find(&jobs); err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, job := range jobs {
		message, _, _ := strings.Cut(job.Exception, "\n")
		rows = append(rows, map[string]any{
			"id": job.ID, "job": job.Name(), "queue": job.Connection + ":" + job.Queue,
			"error": support.Truncate(message, 300), "failed_at": job.FailedAt,
		})
	}
	total, err := facades.Orm().Query().Table(failedJobsTable()).Count()
	if err != nil {
		return nil, err
	}
	var queue any
	if depth := NewFailedJobService().Depth(); depth != nil {
		queue = map[string]any{"waiting": depth.Pending, "delayed": depth.Delayed, "running": depth.Reserved, "oldest_waiting": depth.Oldest}
	}

	return map[string]any{"failed_total": total, "failed": rows, "queue": queue}, nil
}

func mcpRecentAlerts(args map[string]any) (any, error) {
	hours := 24
	if n, ok := argUint(args, "hours"); ok {
		hours = min(max(int(n), 1), 168)
	}
	since := carbon.NewDateTime(carbon.Now().SubHours(hours))
	var alerts []models.AdminAlert
	if err := facades.Orm().Query().Where("created_at > ?", since).OrderByDesc("id").Limit(100).Find(&alerts); err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, alert := range alerts {
		rows = append(rows, map[string]any{"kind": alert.Kind, "count": alert.Count, "at": alert.CreatedAt})
	}

	return map[string]any{"hours": hours, "alerts": rows}, nil
}

func mcpActivityLog(args map[string]any) (any, error) {
	query := facades.Orm().Query()
	if id, ok := argUint(args, "user_id"); ok {
		query = query.Where("actor_type", "user").Where("actor_id", id)
	}
	if id, ok := argUint(args, "team_id"); ok {
		query = query.Where("team_id", id)
	}
	if action := argText(args, "action"); action != "" {
		query = query.Where("action LIKE ? ESCAPE '!'", support.EscapeLike(action)+"%")
	}
	var entries []models.ActivityLog
	if err := query.OrderByDesc("id").Limit(argLimit(args, 20, 50)).Find(&entries); err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for _, entry := range entries {
		var properties map[string]any
		if len(entry.Properties) > 0 {
			_ = json.Unmarshal([]byte(entry.Properties), &properties)
		}
		// Any IP address in them is masked too.
		for key, value := range properties {
			if ip, ok := value.(string); ok && (key == "ip" || strings.HasSuffix(key, "_ip")) {
				properties[key] = MaskIP(ip)
			}
		}
		rows = append(rows, map[string]any{
			"at": entry.CreatedAt, "action": entry.Action, "actor": entry.ActorType, "actor_id": entry.ActorID,
			"team_id": entry.TeamID, "subject": entry.SubjectType, "subject_id": entry.SubjectID,
			"properties": properties, "ip": MaskIP(entry.IP),
		})
	}

	return map[string]any{"entries": rows}, nil
}

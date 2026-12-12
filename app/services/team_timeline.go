package services

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

// What happened to a team, newest first, for the admin's team page: its
// audit trail, its invoices raised and paid, what the gateway said about
// their payments, and what its members were told about it.

// TimelinePage is the number of events on one page of the timeline.
const TimelinePage = 30

// notificationsScanned: a member's notifications may be about other teams.
const notificationsScanned = 200

// Timeline event kinds.
const (
	TimelineActivity       = "activity"
	TimelineInvoiceCreated = "invoice_created"
	TimelineInvoicePaid    = "invoice_paid"
	TimelinePayment        = "payment"
	TimelineNotification   = "notification"
)

// TimelineEvent is one thing that happened to a team. Which fields are set
// depends on Kind.
type TimelineEvent struct {
	At   *carbon.DateTime
	Kind string

	// activity
	Action, ActorType, ActorName string
	ActorID                      *uint
	Properties                   map[string]any
	// invoices and payments
	InvoiceID                        uint
	Number, Plan, Period, Status     string
	Amount                           uint64
	Outcome, Source, Gateway, Detail string
	// notifications
	UserID      uint
	To, Title   string
	Description string
}

// TeamTimeline is one page of events before `before` (all when nil), and
// the cursor of the next page when there are older ones.
func TeamTimeline(team *models.Team, before *carbon.DateTime) ([]TimelineEvent, *carbon.DateTime) {
	var events []TimelineEvent
	events = append(events, timelineActivity(team, before)...)
	events = append(events, timelineInvoices(team, before)...)
	events = append(events, timelinePayments(team, before)...)
	events = append(events, timelineNotifications(team, before)...)
	sort.SliceStable(events, func(i, j int) bool { return events[i].At.Gt(events[j].At.Carbon) })
	if len(events) <= TimelinePage {
		return events, nil
	}
	events = events[:TimelinePage]

	return events, events[len(events)-1].At
}

func olderThan(column string, before *carbon.DateTime) (string, []any) {
	if before == nil {
		return "1 = 1", nil
	}

	return column + " < ?", []any{before}
}

func timelineActivity(team *models.Team, before *carbon.DateTime) []TimelineEvent {
	var rows []struct {
		ActorType  string
		ActorID    *uint
		ActorName  string
		Action     string
		Properties *string
		CreatedAt  *carbon.DateTime
	}
	where, args := olderThan("a.created_at", before)
	_ = facades.Orm().Query().Table("activity_logs a").
		Join("LEFT JOIN users uu ON a.actor_type = 'user' AND uu.id = a.actor_id").
		Join("LEFT JOIN admins au ON a.actor_type = 'admin' AND au.id = a.actor_id").
		Select("a.actor_type", "a.actor_id", "a.action", "a.properties", "a.created_at",
			"COALESCE(NULLIF(au.name, ''), au.email, NULLIF(uu.name, ''), uu.email, '') AS actor_name").
		Where("(a.team_id = ? OR (a.subject_type = 'team' AND a.subject_id = ?))", team.ID, team.ID).
		Where(where, args...).
		OrderByDesc("a.created_at").Limit(TimelinePage + 1).Get(&rows)

	events := make([]TimelineEvent, 0, len(rows))
	for _, row := range rows {
		event := TimelineEvent{At: row.CreatedAt, Kind: TimelineActivity, Action: row.Action,
			ActorType: row.ActorType, ActorID: row.ActorID, ActorName: row.ActorName}
		if row.Properties != nil {
			_ = json.Unmarshal([]byte(*row.Properties), &event.Properties)
		}
		events = append(events, event)
	}

	return events
}

func invoiceEvent(invoice *models.Invoice, kind string, at *carbon.DateTime) TimelineEvent {
	return TimelineEvent{At: at, Kind: kind, InvoiceID: invoice.ID, Number: invoice.Number, Plan: invoice.PlanName,
		Period: invoice.Period, Status: invoice.Status, Amount: invoice.Amount}
}

func timelineInvoices(team *models.Team, before *carbon.DateTime) []TimelineEvent {
	var events []TimelineEvent
	var raised, paid []models.Invoice
	where, args := olderThan("created_at", before)
	_ = facades.Orm().Query().Where("team_id", team.ID).Where(where, args...).
		OrderByDesc("created_at").Limit(TimelinePage + 1).Find(&raised)
	for i := range raised {
		events = append(events, invoiceEvent(&raised[i], TimelineInvoiceCreated, raised[i].CreatedAt))
	}
	where, args = olderThan("paid_at", before)
	_ = facades.Orm().Query().Where("team_id", team.ID).WhereNotNull("paid_at").Where(where, args...).
		OrderByDesc("paid_at").Limit(TimelinePage + 1).Find(&paid)
	for i := range paid {
		events = append(events, invoiceEvent(&paid[i], TimelineInvoicePaid, paid[i].PaidAt))
	}

	return events
}

// timelinePayments leaves out the noise: a payment opened, still unpaid or
// reported again says nothing the invoice does not.
func timelinePayments(team *models.Team, before *carbon.DateTime) []TimelineEvent {
	var rows []struct {
		InvoiceID uint
		Number    string
		Outcome   string
		Source    string
		Gateway   string
		Message   *string
		CreatedAt *carbon.DateTime
	}
	where, args := olderThan("e.created_at", before)
	_ = facades.Orm().Query().Table("payment_events e").
		Join("JOIN invoices i ON i.id = e.invoice_id").
		Select("e.invoice_id", "i.number", "e.outcome", "e.source", "e.gateway", "e.message", "e.created_at").
		Where("i.team_id", team.ID).
		WhereNotIn("e.outcome", []any{PaymentOutcomeOpened, PaymentOutcomePending, PaymentOutcomeRepeated, PaymentOutcomeIgnored}).
		Where(where, args...).
		OrderByDesc("e.created_at").Limit(TimelinePage + 1).Get(&rows)

	events := make([]TimelineEvent, 0, len(rows))
	for _, row := range rows {
		event := TimelineEvent{At: row.CreatedAt, Kind: TimelinePayment, InvoiceID: row.InvoiceID, Number: row.Number,
			Outcome: row.Outcome, Source: row.Source, Gateway: row.Gateway}
		if row.Message != nil {
			event.Detail = *row.Message
		}
		events = append(events, event)
	}

	return events
}

// timelineNotifications: what its members were told about this team, the
// notifications whose link leads into it.
func timelineNotifications(team *models.Team, before *carbon.DateTime) []TimelineEvent {
	var members []uint
	_ = facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", team.ID).Pluck("user_id", &members)
	members = append(members, team.OwnerID)

	var rows []models.Notification
	where, args := olderThan("created_at", before)
	_ = facades.Orm().Query().WhereIn("user_id", toAny(members)).Where(where, args...).
		OrderByDesc("created_at").Limit(notificationsScanned).Find(&rows)

	home := fmt.Sprintf("/teams/%d", team.ID)
	emails := map[uint]string{}
	var events []TimelineEvent
	for _, row := range rows {
		var data struct {
			URL string `json:"url"`
		}
		if row.Data == "" || json.Unmarshal([]byte(row.Data), &data) != nil {
			continue
		}
		if data.URL != home && !strings.HasPrefix(data.URL, home+"/") {
			continue
		}
		if _, ok := emails[row.UserID]; !ok {
			var user models.User
			_ = facades.Orm().Query().Where("id", row.UserID).First(&user)
			emails[row.UserID] = user.Email
		}
		events = append(events, TimelineEvent{At: row.CreatedAt, Kind: TimelineNotification, UserID: row.UserID,
			To: emails[row.UserID], Title: row.Title, Description: row.Body})
		if len(events) > TimelinePage {
			break
		}
	}

	return events
}

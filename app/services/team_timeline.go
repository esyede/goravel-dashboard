package services

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// What happened to a team, newest first, for the admin's team page: its
// audit trail, its invoices raised and paid, what the gateway said about
// their payments, and what its members were told about it.

// TimelinePage is the number of events on one page of the timeline.
const TimelinePage = 30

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
	// ID is the source row's, to order events of one moment the same way
	// on every page.
	ID uint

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

// TimelineCursor is where a page starts: events at At or older, less the
// first Skip of those at exactly At (shown already). Rows written in one
// request often share their second, so the time alone would lose some at
// a page break.
type TimelineCursor struct {
	At   *carbon.DateTime
	Skip int
}

// TeamTimeline is one page of events from cursor (the newest when nil), and
// where the next page starts when there are older ones.
func TeamTimeline(team *models.Team, cursor *TimelineCursor) ([]TimelineEvent, *TimelineCursor) {
	var before *carbon.DateTime
	skip := 0
	if cursor != nil {
		before, skip = cursor.At, cursor.Skip
	}
	// Each source gives enough to fill the page past the events skipped.
	take := TimelinePage + 1 + skip
	var events []TimelineEvent
	events = append(events, timelineActivity(team, before, take)...)
	events = append(events, timelineInvoices(team, before, take)...)
	events = append(events, timelinePayments(team, before, take)...)
	events = append(events, timelineNotifications(team, before, take)...)
	kept := events[:0]
	for _, event := range events {
		if event.At != nil {
			kept = append(kept, event)
		}
	}
	events = kept
	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if !a.At.Eq(b.At.Carbon) {
			return a.At.Gt(b.At.Carbon)
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.ID > b.ID
	})
	if cursor != nil {
		shown := 0
		for shown < len(events) && shown < skip && events[shown].At.Eq(before.Carbon) {
			shown++
		}
		events = events[shown:]
	}
	if len(events) <= TimelinePage {
		return events, nil
	}
	events = events[:TimelinePage]
	last := events[len(events)-1].At
	next := &TimelineCursor{At: last}
	for _, event := range events {
		if event.At.Eq(last.Carbon) {
			next.Skip++
		}
	}
	if cursor != nil && before.Eq(last.Carbon) {
		next.Skip += skip
	}

	return events, next
}

func atOrBefore(column string, before *carbon.DateTime) (string, []any) {
	if before == nil {
		return "1 = 1", nil
	}

	return column + " <= ?", []any{before}
}

func timelineActivity(team *models.Team, before *carbon.DateTime, take int) []TimelineEvent {
	var rows []struct {
		ID         uint
		ActorType  string
		ActorID    *uint
		ActorName  string
		Action     string
		Properties *string
		CreatedAt  *carbon.DateTime
	}
	where, args := atOrBefore("a.created_at", before)
	_ = facades.Orm().Query().Table("activity_logs a").
		Join("LEFT JOIN users uu ON a.actor_type = 'user' AND uu.id = a.actor_id").
		Join("LEFT JOIN admins au ON a.actor_type = 'admin' AND au.id = a.actor_id").
		Select("a.id", "a.actor_type", "a.actor_id", "a.action", "a.properties", "a.created_at",
			"COALESCE(NULLIF(au.name, ''), au.email, NULLIF(uu.name, ''), uu.email, '') AS actor_name").
		Where("(a.team_id = ? OR (a.subject_type = 'team' AND a.subject_id = ?))", team.ID, team.ID).
		Where(where, args...).
		OrderByDesc("a.created_at").OrderByDesc("a.id").Limit(take).Get(&rows)

	events := make([]TimelineEvent, 0, len(rows))
	for _, row := range rows {
		event := TimelineEvent{At: row.CreatedAt, Kind: TimelineActivity, ID: row.ID, Action: row.Action,
			ActorType: row.ActorType, ActorID: row.ActorID, ActorName: row.ActorName}
		if row.Properties != nil {
			_ = json.Unmarshal([]byte(*row.Properties), &event.Properties)
		}
		events = append(events, event)
	}

	return events
}

func invoiceEvent(invoice *models.Invoice, kind string, at *carbon.DateTime) TimelineEvent {
	return TimelineEvent{At: at, Kind: kind, ID: invoice.ID, InvoiceID: invoice.ID, Number: invoice.Number,
		Plan: invoice.PlanName, Period: invoice.Period, Status: invoice.Status, Amount: invoice.Amount}
}

func timelineInvoices(team *models.Team, before *carbon.DateTime, take int) []TimelineEvent {
	var events []TimelineEvent
	var raised, paid []models.Invoice
	where, args := atOrBefore("created_at", before)
	_ = facades.Orm().Query().Where("team_id", team.ID).Where(where, args...).
		OrderByDesc("created_at").OrderByDesc("id").Limit(take).Find(&raised)
	for i := range raised {
		events = append(events, invoiceEvent(&raised[i], TimelineInvoiceCreated, raised[i].CreatedAt))
	}
	where, args = atOrBefore("paid_at", before)
	_ = facades.Orm().Query().Where("team_id", team.ID).WhereNotNull("paid_at").Where(where, args...).
		OrderByDesc("paid_at").OrderByDesc("id").Limit(take).Find(&paid)
	for i := range paid {
		events = append(events, invoiceEvent(&paid[i], TimelineInvoicePaid, paid[i].PaidAt))
	}

	return events
}

// timelinePayments leaves out the noise: a payment opened, still unpaid or
// reported again says nothing the invoice does not.
func timelinePayments(team *models.Team, before *carbon.DateTime, take int) []TimelineEvent {
	var rows []struct {
		ID        uint
		InvoiceID uint
		Number    string
		Outcome   string
		Source    string
		Gateway   string
		Message   *string
		CreatedAt *carbon.DateTime
	}
	where, args := atOrBefore("e.created_at", before)
	_ = facades.Orm().Query().Table("payment_events e").
		Join("JOIN invoices i ON i.id = e.invoice_id").
		Select("e.id", "e.invoice_id", "i.number", "e.outcome", "e.source", "e.gateway", "e.message", "e.created_at").
		Where("i.team_id", team.ID).
		WhereNotIn("e.outcome", []any{PaymentOutcomeOpened, PaymentOutcomePending, PaymentOutcomeRepeated, PaymentOutcomeIgnored}).
		Where(where, args...).
		OrderByDesc("e.created_at").OrderByDesc("e.id").Limit(take).Get(&rows)

	events := make([]TimelineEvent, 0, len(rows))
	for _, row := range rows {
		event := TimelineEvent{At: row.CreatedAt, Kind: TimelinePayment, ID: row.ID, InvoiceID: row.InvoiceID,
			Number: row.Number, Outcome: row.Outcome, Source: row.Source, Gateway: row.Gateway}
		if row.Message != nil {
			event.Detail = *row.Message
		}
		events = append(events, event)
	}

	return events
}

// timelineNotifications: what its members were told about this team, the
// notifications whose link leads into it. Narrowed in SQL (the link as
// text), then checked exactly.
func timelineNotifications(team *models.Team, before *carbon.DateTime, take int) []TimelineEvent {
	var members []uint
	_ = facades.Orm().Query().Model(&models.TeamUser{}).Where("team_id", team.ID).Pluck("user_id", &members)
	members = append(members, team.OwnerID)

	home := fmt.Sprintf("/teams/%d", team.ID)
	data := support.AsText("data")
	var rows []models.Notification
	where, args := atOrBefore("created_at", before)
	_ = facades.Orm().Query().WhereIn("user_id", toAny(members)).
		Where("("+data+" LIKE ? ESCAPE '!' OR "+data+" LIKE ? ESCAPE '!')",
			"%"+support.EscapeLike(home+"/")+"%", "%"+support.EscapeLike(`"`+home+`"`)+"%").
		Where(where, args...).
		OrderByDesc("created_at").OrderByDesc("id").Limit(take).Find(&rows)

	emails := map[uint]string{}
	var events []TimelineEvent
	for _, row := range rows {
		var link struct {
			URL string `json:"url"`
		}
		if row.Data == "" || json.Unmarshal([]byte(row.Data), &link) != nil {
			continue
		}
		if link.URL != home && !strings.HasPrefix(link.URL, home+"/") {
			continue
		}
		if _, ok := emails[row.UserID]; !ok {
			var user models.User
			_ = facades.Orm().Query().Where("id", row.UserID).First(&user)
			emails[row.UserID] = user.Email
		}
		events = append(events, TimelineEvent{At: row.CreatedAt, Kind: TimelineNotification, ID: row.ID, UserID: row.UserID,
			To: emails[row.UserID], Title: row.Title, Description: row.Body})
	}

	return events
}

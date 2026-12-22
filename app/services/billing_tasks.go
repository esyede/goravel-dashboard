package services

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// ---- Entitlements provider ------------------------------------------------

// billingEntitlements answers TeamLimit / TeamAllows from the team's
// effective plan while the billing feature is on (D24, D25). Keys a plan
// does not set, and every key while billing is off, get "no opinion".
type billingEntitlements struct{}

func init() {
	builtinEntitlementProviders = append(builtinEntitlementProviders, billingEntitlements{})
	SetEntitlementProviders(builtinEntitlementProviders...)
}

func (billingEntitlements) TeamLimit(team *models.Team, key string) (int, bool) {
	if !FeatureEnabled(nil, FeatureBilling) {
		return 0, false
	}
	value, ok := teamPlanEntitlements(team).Limits[key]

	return value, ok
}

func (billingEntitlements) TeamAllows(ctx http.Context, team *models.Team, key string) (bool, bool) {
	if !FeatureEnabled(ctx, FeatureBilling) {
		return false, false
	}
	value, ok := requestPlanEntitlements(ctx, team).Allows[key]

	return value, ok
}

// requestPlanEntitlements is teamPlanEntitlements read once per request: a
// page asks for every capability, each two cache reads (round trips on
// redis) otherwise.
func requestPlanEntitlements(ctx http.Context, team *models.Team) PlanEntitlements {
	if ctx == nil {
		return teamPlanEntitlements(team)
	}
	key := "billing.entitlements." + strconv.FormatUint(uint64(team.ID), 10)
	if cached, ok := ctx.Value(key).(PlanEntitlements); ok {
		return cached
	}
	out := teamPlanEntitlements(team)
	ctx.WithValue(key, out)

	return out
}

// teamPlanEntitlements is the effective plan's entitlements, cached a
// minute per team (and dropped by every billing change).
func teamPlanEntitlements(team *models.Team) PlanEntitlements {
	var out PlanEntitlements
	key := "billing.team." + billingCacheVersion() + "." + strconv.FormatUint(uint64(team.ID), 10)
	err := rememberJSON(key, time.Minute, func() (any, error) {
		return NewPlanService().Entitlements(NewBillingService().Status(team).Plan), nil
	}, &out)
	if err != nil {
		facades.Log().Error(fmt.Sprintf("team plan entitlements: %v", err))
	}

	return out
}

const billingVersionKey = "billing.cache_version"

func billingCacheVersion() string {
	return facades.Cache().GetString(billingVersionKey, "0")
}

// ForgetBillingCache invalidates every cached team plan (a new version key).
func ForgetBillingCache() {
	_ = facades.Cache().Forever(billingVersionKey, strconv.FormatInt(time.Now().UnixNano(), 36))
}

// ---- Scheduled work -------------------------------------------------------

// BillingRunResult counts what one run did.
type BillingRunResult struct {
	Checked, Renewals, Reminders, Expired, Ended int
}

// Run is the billing heartbeat (artisan billing:run, every 5 minutes): ask
// the gateway about open payments, issue renewal invoices, send reminders,
// expire overdue invoices and tell teams whose plan ended. Each step is
// idempotent.
func (r *BillingService) Run() BillingRunResult {
	var result BillingRunResult
	if err := deliverBillingMail(nil); err != nil {
		facades.Log().Error("process billing mail outbox: " + err.Error())
	}
	// Before the billing switch, as callbacks are: a payment made before it
	// was switched off still counts.
	result.Checked = r.reconcilePending() + r.reconcile()
	if !FeatureEnabled(nil, FeatureBilling) {
		return result
	}
	now := carbon.Now()
	grace := billingDays("grace_days")

	// Renewal invoices. Teams with an open invoice are skipped in the query
	// (issueRenewal checks again under the lock), not one by one.
	renewalDays := billingDays("renewal_days")
	eachBillingSubscription(func() orm.Query {
		return facades.Orm().Query().WhereIn("period", []any{models.PeriodMonthly, models.PeriodYearly}).
			WhereNull("canceled_at").Where("cancel_at_period_end", false).
			Where("ends_at <= ?", carbon.NewDateTime(now.Copy().AddDays(renewalDays))).
			Where("ends_at > ?", carbon.NewDateTime(now.Copy().SubDays(grace))).
			Where("NOT EXISTS (SELECT 1 FROM invoices i WHERE i.team_id = subscriptions.team_id AND i.status = ?)", models.InvoiceUnpaid)
	}, func(sub *models.Subscription) {
		if r.issueRenewal(sub, grace, renewalDays) {
			result.Renewals++
		}
	})

	eachBillingSubscription(func() orm.Query {
		return facades.Orm().Query().WhereNull("canceled_at").Where("cancel_at_period_end", false).
			Where("ends_at > ?", carbon.NewDateTime(now)).Where("ends_at <= ?", carbon.NewDateTime(now.Copy().AddDays(7)))
	}, func(sub *models.Subscription) {
		if r.remind(sub) {
			result.Reminders++
		}
	})

	// Overdue invoices.
	expired, err := facades.Orm().Query().Model(&models.Invoice{}).Where("status", models.InvoiceUnpaid).
		Where("due_at < ?", carbon.NewDateTime(now)).Update("status", models.InvoiceExpired)
	if err != nil {
		facades.Log().Error(fmt.Sprintf("billing run: expire invoices: %v", err))
	} else {
		result.Expired = int(expired.RowsAffected)
	}

	// Plans that ended (trial over, or grace over).
	eachBillingSubscription(func() orm.Query {
		return facades.Orm().Query().WhereNull("canceled_at").WhereNull("ended_notified_at").
			Where("ends_at <= ?", carbon.NewDateTime(now))
	}, func(sub *models.Subscription) {
		if subscriptionStateWithGrace(sub, grace) != BillingFree {
			return // still in grace
		}
		// Claim with a conditional update: never overwrite a row a payment
		// just extended, and notify once even with several schedulers.
		claimed, err := facades.Orm().Query().Model(&models.Subscription{}).Where("id", sub.ID).
			WhereNull("canceled_at").WhereNull("ended_notified_at").Where("ends_at <= ?", carbon.NewDateTime(now.Copy().SubDays(lapsedGrace(sub, grace)))).
			Update("ended_notified_at", carbon.NewDateTime(now))
		if err != nil || claimed.RowsAffected == 0 {
			return
		}
		result.Ended++
		if team, owner := billingTeam(sub.TeamID); team != nil && owner != nil {
			plan, _ := r.plans.Find(sub.PlanID)
			notify(owner, "billing.ended", map[string]string{"plan": planName(plan), "team": team.Name}, map[string]any{"url": billingURL(team)})
		}
	})
	if result.Ended > 0 {
		ForgetBillingCache()
	}

	return result
}

func eachBillingSubscription(query func() orm.Query, visit func(*models.Subscription)) {
	var lastID uint
	for {
		var rows []models.Subscription
		if err := query().Where("id > ?", lastID).OrderBy("id").Limit(200).Get(&rows); err != nil {
			facades.Log().Error("billing run: list subscriptions: " + err.Error())
			return
		}
		if len(rows) == 0 {
			return
		}
		lastID = rows[len(rows)-1].ID
		for i := range rows {
			visit(&rows[i])
		}
	}
}

// lapsedGrace is the grace a lapsed subscription had (none for trials and
// for plans cancelled at period end; see subscriptionState).
func lapsedGrace(sub *models.Subscription, grace int) int {
	if sub.Period == models.PeriodTrial || sub.CancelAtPeriodEnd {
		return 0
	}

	return grace
}

// issueRenewal creates the renewal invoice of a subscription (once). The
// subscription row is locked while checking and issuing, so concurrent
// schedulers (several replicas) cannot both issue one.
func (r *BillingService) issueRenewal(sub *models.Subscription, grace, renewalDays int) bool {
	team, _ := billingTeam(sub.TeamID)
	if team == nil {
		return false
	}
	issued := false
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		locked, err := lockedSubscription(tx, sub.TeamID)
		if err != nil || locked == nil || locked.ID != sub.ID || locked.CancelAtPeriodEnd || locked.CanceledAt != nil {
			return err
		}
		now := carbon.Now()
		if (locked.Period != models.PeriodMonthly && locked.Period != models.PeriodYearly) ||
			locked.EndsAt == nil || locked.EndsAt.Gt(now.Copy().AddDays(renewalDays)) ||
			!locked.EndsAt.Gt(now.Copy().SubDays(grace)) {
			return nil
		}
		// Any open invoice (renewal or an upgrade being paid) wins.
		var open int64
		if open, err = tx.Model(&models.Invoice{}).Where("team_id", team.ID).Where("status", models.InvoiceUnpaid).Count(); err != nil || open > 0 {
			return err
		}
		issued, err = r.issueRenewalLocked(tx, team, locked, grace)
		return err
	})
	if err != nil {
		facades.Log().Error(fmt.Sprintf("renewal of team %d: %v", team.ID, err))
		return false
	}

	return issued
}

func (r *BillingService) issueRenewalLocked(tx orm.Query, team *models.Team, sub *models.Subscription, grace int) (bool, error) {
	planID, period := sub.PlanID, sub.Period
	if sub.NextPlanID != nil {
		planID = *sub.NextPlanID
	}
	if sub.NextPeriod != nil {
		period = *sub.NextPeriod
	}
	plan, err := r.sellable(planID)
	if err != nil || plan.Price(period) == 0 {
		facades.Log().Warning(fmt.Sprintf("renewal of team %d skipped: plan %d is not sold %s", team.ID, planID, period))
		return false, nil
	}
	due := sub.EndsAt.Copy().AddDays(grace)
	if due.Lt(carbon.Now()) {
		due = carbon.Now().AddDays(1)
	}
	if _, err := r.issueWith(tx, team, plan, period, models.InvoiceRenewal, due, nil); err != nil {
		return false, err
	}

	return true, nil
}

// remind sends the reminder of the stage the subscription has reached.
func (r *BillingService) remind(sub *models.Subscription) bool {
	left := int((sub.EndsAt.StdTime().Sub(carbon.Now().StdTime()) + 24*time.Hour - time.Second) / (24 * time.Hour))
	if left < 1 {
		left = 1
	}
	stage := 0
	for _, s := range []int{1, 3, 7} {
		if left <= s {
			stage = s
			break
		}
	}
	if stage == 0 || (sub.ReminderStage != 0 && sub.ReminderStage <= stage) {
		return false
	}
	// Claim the stage atomically and touch only that column: a full Save
	// of this (possibly stale) row could undo a payment made meanwhile.
	claimed, err := facades.Orm().Query().Model(&models.Subscription{}).Where("id", sub.ID).
		Where("ends_at = ?", sub.EndsAt).WhereNull("canceled_at").Where("cancel_at_period_end", false).Where("(reminder_stage = 0 OR reminder_stage > ?)", stage).
		Update("reminder_stage", stage)
	if err != nil || claimed.RowsAffected == 0 {
		return false
	}
	sub.ReminderStage = stage

	team, owner := billingTeam(sub.TeamID)
	if team == nil || owner == nil {
		return false
	}
	plan, _ := r.plans.Find(sub.PlanID)
	replaces := map[string]string{"plan": planName(plan), "team": team.Name, "days": strconv.Itoa(left), "date": formatDate(owner, sub.EndsAt)}
	if sub.Period == models.PeriodTrial {
		notify(owner, "billing.trial_ending", replaces, map[string]any{"url": billingURL(team)})
		return true
	}

	link := billingURL(team)
	amount := ""
	if invoice := r.openInvoice(team, models.InvoiceRenewal); invoice != nil {
		link = invoiceURL(team, invoice)
		amount = support.FormatIDR(invoice.Amount)
	}
	notify(owner, "billing.reminder", replaces, map[string]any{"url": link})
	r.mail("billing.reminder", owner, map[string]string{
		"team": team.Name, "plan": replaces["plan"], "days": replaces["days"], "date": replaces["date"],
		"amount": amount, "link": absoluteURL(link),
	})

	return true
}

func recordPaidNotice(tx orm.Query, team *models.Team, invoice *models.Invoice, notificationsEnabled bool) error {
	var owner models.User
	if err := tx.Where("id", team.OwnerID).FirstOrFail(&owner); err != nil {
		return err
	}
	var sub models.Subscription
	if err := tx.Where("team_id", team.ID).FirstOrFail(&sub); err != nil {
		return err
	}
	until := formatDate(&owner, sub.EndsAt)
	link := invoiceURL(team, invoice)
	if notificationsEnabled {
		replaces := map[string]string{"plan": invoice.PlanName, "team": team.Name, "date": until}
		if err := NewNotificationService().notifyTextIn(tx, &owner, "billing.paid", replaces, map[string]any{"url": link}); err != nil {
			return err
		}
	}
	data, err := json.Marshal(map[string]string{
		"team": team.Name, "plan": invoice.PlanName, "number": invoice.Number,
		"amount": support.FormatIDR(invoice.TotalAmount), "date": until, "link": absoluteURL(link),
	})
	if err != nil {
		return err
	}
	return tx.Create(&models.BillingMail{InvoiceID: invoice.ID, Recipient: owner.Email, Locale: owner.Locale,
		Data: models.JSON(data), AvailableAt: carbon.Now().Timestamp()})
}

func deliverBillingMail(invoiceID *uint) error {
	available := carbon.Now().Timestamp()
	query := facades.Orm().Query().Where("available_at <= ?", available)
	if invoiceID != nil {
		query = query.Where("invoice_id", *invoiceID)
	}
	var rows []models.BillingMail
	if err := query.OrderBy("id").Limit(100).Get(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		claimed, err := facades.Orm().Query().Model(&models.BillingMail{}).
			Where("id", row.ID).Where("available_at <= ?", available).Update("available_at", available+300)
		if err != nil {
			return err
		}
		if claimed.RowsAffected == 0 {
			continue
		}
		var data map[string]string
		if err := json.Unmarshal([]byte(row.Data), &data); err != nil {
			return err
		}
		if err := NewMailService().Send("billing.paid", row.Locale, row.Recipient, data); err != nil {
			facades.Log().Error("billing mail will be retried: " + err.Error())
			continue
		}
		if _, err := facades.Orm().Query().Delete(&row); err != nil {
			return err
		}
	}
	return nil
}

func (r *BillingService) mail(key string, to *models.User, data map[string]string) {
	if err := NewMailService().Send(key, to.Locale, to.Email, data); err != nil {
		facades.Log().Error(fmt.Sprintf("mail %s: %v", key, err))
	}
}

func billingTeam(id uint) (*models.Team, *models.User) {
	var team models.Team
	if err := facades.Orm().Query().Where("id", id).First(&team); err != nil || team.ID == 0 {
		return nil, nil
	}

	return &team, userByID(team.OwnerID)
}

func planName(plan *models.Plan) string {
	if plan == nil {
		return ""
	}

	return plan.Name
}

func billingURL(team *models.Team) string {
	return fmt.Sprintf("/teams/%d/billing", team.ID)
}

func invoiceURL(team *models.Team, invoice *models.Invoice) string {
	return fmt.Sprintf("/teams/%d/billing/invoices/%s", team.ID, invoice.Number)
}

func absoluteURL(path string) string {
	return support.Link(path, "")
}

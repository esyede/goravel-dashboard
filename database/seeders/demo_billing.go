package seeders

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
)

// planBilling gives the teams every subscription state the module knows
// (D25): active monthly with an open renewal, yearly with a scheduled
// downgrade, trialing, in grace, ended, renewal stopped, granted by an admin
// and ended by an admin — with the invoices (paid, unpaid with a live or a
// lapsed payment, expired, canceled) and owner notifications that go with
// them. The billing feature stays off until an admin switches it on.
func (d *demo) planBilling() {
	// Acme Inc: Pro monthly since day 85; this period's renewal is open and
	// a BRIVA virtual account is waiting for payment.
	d.subscribe("acme", "pro", models.PeriodMonthly, d.ago(85, 9, 20), d.in(5), func(sub *models.Subscription) { sub.ReminderStage = 7 })
	d.paid("acme", "pro", models.PeriodMonthly, models.InvoiceNew, d.ago(85, 9, 15), d.ago(85, 9, 20), "BRIVA", d.ago(55, 9, 20))
	d.paid("acme", "pro", models.PeriodMonthly, models.InvoiceRenewal, d.ago(62, 0, 5), d.ago(56, 20, 0), "QRIS", d.ago(25, 9, 20))
	d.paid("acme", "pro", models.PeriodMonthly, models.InvoiceRenewal, d.ago(32, 0, 5), d.ago(27, 11, 40), "MANDIRIVA", d.in(5))
	var open *models.Invoice
	d.issue("acme", "pro", models.PeriodMonthly, models.InvoiceRenewal, d.ago(2, 0, 5), d.in(8), "", &open)
	d.reminder("acme", "pro", 7, d.in(5), &open, d.ago(2, 0, 6))
	d.attempt(&open, "BRIVA", d.ago(1, 20, 10), d.in(1), true)

	// Globex Corp: Business yearly, moving down to Pro monthly at renewal.
	// Hana first picked monthly, then cancelled that invoice.
	var first *models.Invoice
	d.issue("globex", "business", models.PeriodMonthly, models.InvoiceNew, d.ago(71, 16, 0), d.ago(64, 16, 0), "hana", &first)
	d.settle(&first, models.InvoiceCanceled, d.ago(70, 9, 50))
	d.paid("globex", "business", models.PeriodYearly, models.InvoiceNew, d.ago(70, 9, 55), d.ago(70, 10, 0), "BCAVA", d.in(295))
	d.subscribe("globex", "business", models.PeriodYearly, d.ago(70, 10, 0), d.in(295), func(sub *models.Subscription) {
		monthly := models.PeriodMonthly
		sub.NextPlanID, sub.NextPeriod = &d.plans["pro"].ID, &monthly
	})

	// Initech: Pro trial ending in 3 days (one trial per owner).
	trialStart := d.ago(11, 9, 0)
	d.subscribe("initech", "pro", models.PeriodTrial, trialStart, d.in(3), func(sub *models.Subscription) {
		sub.TrialUsedAt, sub.ReminderStage = dt(trialStart), 3
		d.stamp("users", d.users["nina"].ID, map[string]any{"trial_used_at": dt(trialStart)})
	})
	for _, row := range []struct{ days, ago int }{{7, 4}, {3, 0}} {
		at := d.ago(row.ago, 0, 5)
		d.at(at, func() {
			team := d.teams["initech"]
			d.notify(d.users["nina"], "billing.trial_ending", d.billingText(team, d.plans["pro"], row.days, d.in(3)), map[string]any{"url": billingURL(team)}, at)
		})
	}

	// Umbrella Labs: Pro monthly ended yesterday; the renewal is unpaid (a
	// QRIS payment lapsed), so the team is in its grace days.
	d.paid("umbrella", "pro", models.PeriodMonthly, models.InvoiceNew, d.ago(61, 13, 50), d.ago(61, 14, 0), "OVO", d.ago(31, 14, 0))
	d.subscribe("umbrella", "pro", models.PeriodMonthly, d.ago(61, 14, 0), d.ago(1, 14, 0), func(sub *models.Subscription) { sub.ReminderStage = 1 })
	d.paid("umbrella", "pro", models.PeriodMonthly, models.InvoiceRenewal, d.ago(38, 0, 5), d.ago(31, 9, 0), "DANA", d.ago(1, 14, 0))
	var late *models.Invoice
	d.issue("umbrella", "pro", models.PeriodMonthly, models.InvoiceRenewal, d.ago(8, 0, 5), d.in(2), "", &late)
	for _, days := range []int{7, 3, 1} {
		d.reminder("umbrella", "pro", days, d.ago(1, 14, 0), &late, d.ago(1+days, 14, 5))
	}
	d.attempt(&late, "QRIS", d.ago(3, 21, 0), d.ago(3, 22, 0), false)

	// Stark Studio: on the legacy Starter plan, which is no longer sold — no
	// renewal could be issued, so it ended after grace. Sinta then opened a
	// Business invoice she let expire, and a Pro invoice she cancelled.
	d.paid("stark", "starter", models.PeriodMonthly, models.InvoiceNew, d.ago(54, 9, 50), d.ago(54, 10, 0), "ALFAMART", d.ago(24, 10, 0))
	d.subscribe("stark", "starter", models.PeriodMonthly, d.ago(54, 10, 0), d.ago(24, 10, 0), func(sub *models.Subscription) {
		sub.ReminderStage, sub.EndedNotifiedAt = 1, dt(d.ago(21, 10, 5))
	})
	for _, days := range []int{7, 3, 1} {
		d.reminder("stark", "starter", days, d.ago(24, 10, 0), nil, d.ago(24+days, 10, 5))
	}
	ended := d.ago(21, 10, 5)
	d.at(ended, func() {
		team := d.teams["stark"]
		d.notify(d.users["sinta"], "billing.ended", map[string]string{"plan": d.plans["starter"].Name, "team": team.Name}, map[string]any{"url": billingURL(team)}, ended)
	})
	var expired, canceled *models.Invoice
	d.issue("stark", "business", models.PeriodMonthly, models.InvoiceNew, d.ago(20, 11, 0), d.ago(13, 11, 0), "sinta", &expired)
	d.attempt(&expired, "INDOMARET", d.ago(20, 11, 5), d.ago(17, 11, 5), false)
	d.settle(&expired, models.InvoiceExpired, d.ago(13, 11, 5))
	d.issue("stark", "pro", models.PeriodMonthly, models.InvoiceNew, d.ago(12, 15, 0), d.ago(5, 15, 0), "sinta", &canceled)
	d.settle(&canceled, models.InvoiceCanceled, d.ago(12, 15, 30))

	// Wayne Enterprises: Pro monthly, renewal switched off by the owner.
	d.paid("wayne", "pro", models.PeriodMonthly, models.InvoiceNew, d.ago(15, 9, 50), d.ago(15, 10, 0), "SHOPEEPAY", d.in(15))
	d.subscribe("wayne", "pro", models.PeriodMonthly, d.ago(15, 10, 0), d.in(15), func(sub *models.Subscription) { sub.CancelAtPeriodEnd = true })

	// Arunika Studio: an admin granted Business for 30 days (support case).
	d.subscribe("arunika", "business", models.PeriodMonthly, d.ago(10, 15, 0), d.in(20), nil)

	// Bumi Hijau Farm: trial ended early by an admin.
	bumiTrial := d.ago(21, 10, 0)
	d.subscribe("bumi", "pro", models.PeriodTrial, bumiTrial, d.ago(7, 10, 0), func(sub *models.Subscription) {
		sub.TrialUsedAt, sub.CanceledAt, sub.EndedNotifiedAt = dt(bumiTrial), dt(d.ago(15, 16, 0)), dt(d.ago(15, 16, 0))
		d.stamp("users", d.users["jessica"].ID, map[string]any{"trial_used_at": dt(bumiTrial)})
	})
}

// subscribe stores the team's subscription as it stands today, created when
// it started.
func (d *demo) subscribe(teamKey, planCode, period string, starts, ends *carbon.Carbon, adjust func(*models.Subscription)) {
	d.at(starts, func() {
		team := d.teams[teamKey]
		sub := models.Subscription{TeamID: team.ID, PlanID: d.plans[planCode].ID, Period: period, StartsAt: dt(starts), EndsAt: dt(ends), CreatedAt: dt(starts), UpdatedAt: dt(starts)}
		if adjust != nil {
			adjust(&sub)
		}
		d.check(facades.Orm().Query().Create(&sub), "subscription of "+team.Name)
		d.created("subscriptions", sub.ID, starts)
	})
}

// issue creates an unpaid invoice with the price of the plan copied in;
// byKey is the owner who opened it ("" = the billing run).
func (d *demo) issue(teamKey, planCode, period, kind string, issued, due *carbon.Carbon, byKey string, out **models.Invoice) {
	random := make([]byte, 3)
	_, _ = d.rng.Read(random)
	d.at(issued, func() {
		team, plan := d.teams[teamKey], d.plans[planCode]
		row := models.Invoice{
			Number: fmt.Sprintf("INV%s%X", issued.Format("Ymd"), random),
			TeamID: &team.ID, TeamName: &team.Name, PlanID: plan.ID, PlanName: plan.Name, Period: period, Kind: kind,
			Status: models.InvoiceUnpaid, Amount: plan.Price(period), DueAt: dt(due),
			CreatedAt: dt(issued), UpdatedAt: dt(issued),
		}
		if byKey != "" {
			row.CreatedBy = &d.users[byKey].ID
		}
		d.check(facades.Orm().Query().Create(&row), "invoice of "+team.Name)
		d.created("invoices", row.ID, issued)
		*out = &row
	})
}

// settle closes an invoice without payment (canceled or expired).
func (d *demo) settle(invoice **models.Invoice, status string, at *carbon.Carbon) {
	d.at(at, func() {
		d.stamp("invoices", (*invoice).ID, map[string]any{"status": status, "updated_at": dt(at)})
	})
}

// paid issues an invoice that was paid through channel at paidAt, and tells
// the owner (billing.paid) until when the team is covered.
func (d *demo) paid(teamKey, planCode, period, kind string, issued, paidAt *carbon.Carbon, channel string, until *carbon.Carbon) {
	var row *models.Invoice
	by := ""
	if kind == models.InvoiceNew {
		by = d.ownerKey(teamKey)
	}
	d.issue(teamKey, planCode, period, kind, issued, issued.Copy().AddDays(7), by, &row)
	opened := paidAt.Copy().SubMinutes(4)
	if !opened.Gt(issued) {
		opened = issued.Copy().AddMinutes(1)
	}
	d.attempt(&row, channel, opened, paidAt.Copy().AddDays(1), false)
	d.at(paidAt, func() {
		team := d.teams[teamKey]
		d.stamp("invoices", row.ID, map[string]any{"status": models.InvoicePaid, "paid_at": dt(paidAt), "gateway_status": services.PaymentPaid, "updated_at": dt(paidAt)})
		if owner := d.userByID(team.OwnerID); owner != nil {
			d.notify(owner, "billing.paid", map[string]string{"plan": d.plans[planCode].Name, "team": team.Name, "date": support.FormatTime(support.AppZone(), dt(until), "d-m-Y")},
				map[string]any{"url": invoiceURL(team, row)}, paidAt)
		}
	})
}

// ownerKey names the cast member who founds a team.
func (d *demo) ownerKey(teamKey string) string {
	return map[string]string{"acme": "demo", "globex": "hana", "initech": "nina", "umbrella": "rudi", "stark": "sinta", "wayne": "tono"}[teamKey]
}

// attempt records a TriPay payment for the invoice: live (still payable)
// or lapsed.
func (d *demo) attempt(invoice **models.Invoice, code string, opened, expires *carbon.Carbon, live bool) {
	salt := uint(d.rng.Intn(9999))
	d.at(opened, func() {
		row := *invoice
		channel, err := services.NewChannelService().FindByCode(code)
		if err != nil {
			d.check(err, "channel "+code)
			return
		}
		fee := channel.FeeFlat
		if percent, err := strconv.ParseFloat(channel.FeePercent, 64); err == nil && percent > 0 {
			fee += uint64(float64(row.Amount)*percent/100 + 0.5)
		}
		status := "EXPIRED"
		if live {
			status = services.PaymentPending
		}
		reference := fmt.Sprintf("T%d%010d", 4000+*row.TeamID, row.ID*7919+salt)
		values := map[string]any{
			"attempts": 1, "gateway": "tripay", "gateway_reference": reference, "gateway_merchant_ref": row.Number + "-1",
			"gateway_status": status, "payment_method": channel.Code, "payment_name": channel.Name,
			"fee_customer": fee, "total_amount": row.Amount + fee, "transaction_expires_at": dt(expires),
			"checkout_url": "https://tripay.co.id/checkout/" + reference, "updated_at": dt(opened),
		}
		steps := []string{"Open your banking app.", "Choose payment → virtual account.", "Enter the pay code shown on this page.", "Check the amount and confirm."}
		switch channel.GroupName {
		case "QRIS":
			values["qr_url"] = "https://tripay.co.id/qr/" + reference
			steps = []string{"Open any banking or e-wallet app that supports QRIS.", "Scan the QR code on this page.", "Check the amount and confirm."}
		case "E-Wallet":
			steps = []string{"You are taken to the " + channel.Name + " app.", "Check the amount and confirm with your PIN."}
		default:
			values["pay_code"] = fmt.Sprintf("8%011d", row.ID*104729+salt)
			if channel.GroupName == "Convenience Store" {
				steps = []string{"Go to the nearest " + channel.Name + " cashier.", "Say you want to pay a TriPay bill and show the pay code.", "Keep the receipt."}
			}
		}
		instructions, _ := json.Marshal([]services.PaymentInstruction{{Title: channel.Name, Steps: steps}})
		values["instructions"] = string(instructions)
		d.stamp("invoices", row.ID, values)
	})
}

// reminder is the 7/3/1-day renewal reminder the billing run sends the owner.
func (d *demo) reminder(teamKey, planCode string, days int, ends *carbon.Carbon, invoice **models.Invoice, at *carbon.Carbon) {
	d.at(at, func() {
		team := d.teams[teamKey]
		link := billingURL(team)
		if invoice != nil && *invoice != nil {
			link = invoiceURL(team, *invoice)
		}
		if owner := d.userByID(team.OwnerID); owner != nil {
			d.notify(owner, "billing.reminder", d.billingText(team, d.plans[planCode], days, ends), map[string]any{"url": link}, at)
		}
	})
}

func (d *demo) billingText(team *models.Team, plan *models.Plan, days int, ends *carbon.Carbon) map[string]string {
	return map[string]string{"plan": plan.Name, "team": team.Name, "days": strconv.Itoa(days), "date": support.FormatTime(support.AppZone(), dt(ends), "d-m-Y")}
}

func (d *demo) userByID(id uint) *models.User {
	for _, user := range d.users {
		if user.ID == id {
			return user
		}
	}

	return nil
}

func billingURL(team *models.Team) string {
	return fmt.Sprintf("/teams/%d/billing", team.ID)
}

func invoiceURL(team *models.Team, invoice *models.Invoice) string {
	return strings.TrimSuffix(billingURL(team), "/") + fmt.Sprintf("/invoices/%d", invoice.ID)
}

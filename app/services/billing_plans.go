package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"

	"goravel/app/models"
	"goravel/app/support"
)

// Plans (D25) are managed in the admin panel. A plan's entitlements answer
// the core's TeamLimit / TeamAllows for its subscribers; a key the plan does
// not set falls back to the admin defaults. The default plan is what teams
// without a (live) subscription get; it is free and never sold.

var ErrPlanNotFound = errors.New("billing.plan_not_found")

var planCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,49}$`)

// PlanEntitlements is a plan's answers; a missing key means "no opinion".
type PlanEntitlements struct {
	Limits map[string]int  `json:"limits,omitempty"`
	Allows map[string]bool `json:"allows,omitempty"`
}

// PlanLimitKeys are the limits a plan can set (core limit keys).
var PlanLimitKeys = []string{LimitTeamInvites, LimitAPITokens, LimitAPITeamRate, LimitNotes, LimitOpenTasks, LimitReminders}

// PlanInput is the admin plan form. Code is ignored on update.
type PlanInput struct {
	Code         string
	Name         string
	Description  string
	PriceMonthly uint64
	PriceYearly  uint64
	SortOrder    int
	Active       bool
	Default      bool
	Entitlements PlanEntitlements
}

type PlanService struct{}

func NewPlanService() *PlanService {
	return &PlanService{}
}

// All lists every plan in display order (admin).
func (r *PlanService) All() []models.Plan {
	var rows []models.Plan
	_ = facades.Orm().Query().OrderBy("sort_order").OrderBy("id").Get(&rows)

	return rows
}

// PlanFilter narrows the admin list.
type PlanFilter struct {
	Status string // "" | active | archived
	Query  string
}

// List is one admin page of plans in display order, and the total.
func (r *PlanService) List(filter PlanFilter, limit, offset int) ([]models.Plan, int64) {
	query := func() orm.Query {
		q := facades.Orm().Query().Model(&models.Plan{})
		switch filter.Status {
		case "active":
			q = q.Where("is_active", true)
		case "archived":
			q = q.Where("is_active", false)
		}
		if text := strings.TrimSpace(filter.Query); text != "" {
			like := "%" + support.EscapeLike(text) + "%"
			q = q.Where("(LOWER(name) LIKE LOWER(?) ESCAPE '!' OR LOWER(code) LIKE LOWER(?) ESCAPE '!')", like, like)
		}
		return q
	}
	total, _ := query().Count()
	var rows []models.Plan
	_ = query().OrderBy("sort_order").OrderBy("id").Limit(limit).Offset(offset).Get(&rows)

	return rows, total
}

// ForSale lists the plans a team can buy: active, not the default, sold
// for at least one period.
func (r *PlanService) ForSale() []models.Plan {
	var rows []models.Plan
	_ = facades.Orm().Query().Where("is_active", true).Where("is_default", false).
		Where("(price_monthly > 0 OR price_yearly > 0)").OrderBy("sort_order").OrderBy("id").Get(&rows)

	return rows
}

// Default is the plan of teams without a live subscription (nil = none:
// the admin defaults apply).
func (r *PlanService) Default() *models.Plan {
	var row models.Plan
	if err := facades.Orm().Query().Where("is_default", true).First(&row); err != nil || row.ID == 0 {
		return nil
	}

	return &row
}

// Find loads one plan.
func (r *PlanService) Find(id uint) (*models.Plan, error) {
	var row models.Plan
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&row); err != nil {
		return nil, ErrPlanNotFound
	}

	return &row, nil
}

// Subscribers counts, per plan, the teams whose subscription is on it.
func (r *PlanService) Subscribers(plans []models.Plan) map[uint]int64 {
	counts := map[uint]int64{}
	if len(plans) == 0 {
		return counts
	}
	ids := make([]uint, 0, len(plans))
	for _, plan := range plans {
		ids = append(ids, plan.ID)
	}
	var rows []struct {
		PlanID uint
		Total  int64
	}
	if err := facades.Orm().Query().Table("subscriptions").Select("plan_id", "COUNT(*) AS total").
		WhereIn("plan_id", toAny(ids)).WhereNull("canceled_at").GroupBy("plan_id").Scan(&rows); err != nil {
		facades.Log().Error("plan subscribers: " + err.Error())
	}
	for _, row := range rows {
		counts[row.PlanID] = row.Total
	}

	return counts
}

// Entitlements decodes a plan's entitlements (empty when unset or broken).
func (r *PlanService) Entitlements(plan *models.Plan) PlanEntitlements {
	var out PlanEntitlements
	if plan != nil && plan.Entitlements != nil {
		_ = json.Unmarshal([]byte(*plan.Entitlements), &out)
	}

	return out
}

// Validate checks the form; creating also checks the code. Field → lang key.
func (r *PlanService) Validate(input PlanInput, existing *models.Plan) map[string]string {
	errs := map[string]string{}
	if existing == nil {
		code := strings.TrimSpace(input.Code)
		switch {
		case !planCodePattern.MatchString(code):
			errs["code"] = "billing.errors.code_format"
		default:
			if taken, _ := facades.Orm().Query().Model(&models.Plan{}).Where("code", code).Count(); taken > 0 {
				errs["code"] = "billing.errors.code_taken"
			}
		}
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		errs["name"] = "billing.errors.name"
	}
	if utf8.RuneCountInString(input.Description) > 500 {
		errs["description"] = "billing.errors.description"
	}
	if input.PriceMonthly > 1_000_000_000 || input.PriceYearly > 10_000_000_000 {
		errs["price_monthly"] = "billing.errors.price"
	}
	if input.Default && (input.PriceMonthly > 0 || input.PriceYearly > 0) {
		errs["is_default"] = "billing.errors.default_free"
	}
	if input.Default && !input.Active {
		errs["is_default"] = "billing.errors.default_active"
	}
	if !input.Default && input.Active && input.PriceMonthly == 0 && input.PriceYearly == 0 {
		errs["price_monthly"] = "billing.errors.price_required"
	}
	for key, value := range input.Entitlements.Limits {
		if value < 0 || value > 1_000_000 {
			errs["limit_"+key] = "billing.errors.limit"
		}
	}

	return errs
}

// Create stores a new plan (the input must have passed Validate).
func (r *PlanService) Create(input PlanInput) (*models.Plan, error) {
	row := models.Plan{Code: strings.TrimSpace(input.Code)}
	r.fill(&row, input)

	return &row, r.save(&row, true)
}

// Update saves the form; the code never changes (D25).
func (r *PlanService) Update(row *models.Plan, input PlanInput) error {
	r.fill(row, input)

	return r.save(row, false)
}

func (r *PlanService) save(row *models.Plan, create bool) error {
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		// One default plan at most. Saves marking a default lock the plans
		// first, so the second clears the first.
		if row.IsDefault {
			var ids []uint
			if err := tx.Model(&models.Plan{}).LockForUpdate().Pluck("id", &ids); err != nil {
				return err
			}
			if _, err := tx.Model(&models.Plan{}).Where("is_default", true).Where("id <> ?", row.ID).Update("is_default", false); err != nil {
				return err
			}
		}
		if create {
			return tx.Create(row)
		}

		return tx.Save(row)
	})
	if err != nil {
		return fmt.Errorf("save plan: %w", err)
	}

	return nil
}

func (r *PlanService) fill(row *models.Plan, input PlanInput) {
	row.Name = strings.TrimSpace(input.Name)
	row.Description = nil
	if description := strings.TrimSpace(input.Description); description != "" {
		row.Description = &description
	}
	row.PriceMonthly, row.PriceYearly = input.PriceMonthly, input.PriceYearly
	row.SortOrder, row.IsActive, row.IsDefault = input.SortOrder, input.Active, input.Default
	row.Entitlements = nil
	if len(input.Entitlements.Limits) > 0 || len(input.Entitlements.Allows) > 0 {
		if encoded, err := json.Marshal(input.Entitlements); err == nil {
			text := string(encoded)
			row.Entitlements = &text
		}
	}
}

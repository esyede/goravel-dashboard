package services

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// Payment channels (D25) are managed by admins: our code and name (what
// members and invoices see), the gateway that processes it and that
// gateway's own code, a display fee, amount limits, order and an on/off
// switch. Moving BRIVA from one provider to another is an edit; a channel
// under maintenance is switched off. Members only see active channels whose
// gateway is configured and whose limits fit the invoice.

var ErrChannelNotFound = errors.New("billing.channel_not_found")

var (
	channelCodePattern    = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_]{1,39}$`)
	channelPercentPattern = regexp.MustCompile(`^\d{1,2}(\.\d{1,2})?$`)
)

// ChannelIconMaxBytes bounds an uploaded icon (stored as a data: URL).
const ChannelIconMaxBytes = 100 << 10

// ChannelInput is the admin channel form. Icon is an https URL (import) or
// kept as is; IconUpload (raw bytes) replaces it.
type ChannelInput struct {
	Code        string
	Name        string
	Description string
	Group       string
	Gateway     string
	GatewayCode string
	FeeFlat     uint64
	FeePercent  string
	FeeMin      uint64
	FeeMax      uint64
	MinAmount   uint64
	MaxAmount   uint64
	ExpiryMin   int
	ExpiryMax   int
	Icon        string
	IconUpload  []byte
	SortOrder   int
	Active      bool
}

// ChannelFilter narrows the admin list.
type ChannelFilter struct {
	Gateway string
	Status  string // "" | active | inactive
	Group   string
	Code    string
	Name    string
}

type ChannelService struct{}

func NewChannelService() *ChannelService {
	return &ChannelService{}
}

// List is one admin page of channels in display order, and the total
// (limit 0 = every channel).
func (r *ChannelService) List(filter ChannelFilter, limit, offset int) ([]models.PaymentChannel, int64) {
	query := r.filtered(filter)
	total, _ := query.Count()
	var rows []models.PaymentChannel
	page := r.filtered(filter).OrderBy("sort_order").OrderBy("code")
	if limit > 0 {
		page = page.Limit(limit).Offset(offset)
	}
	_ = page.Get(&rows)

	return rows, total
}

func (r *ChannelService) filtered(filter ChannelFilter) orm.Query {
	query := facades.Orm().Query().Model(&models.PaymentChannel{})
	if filter.Gateway != "" {
		query = query.Where("gateway", filter.Gateway)
	}
	switch filter.Status {
	case "active":
		query = query.Where("is_active", true)
	case "inactive":
		query = query.Where("is_active", false)
	}
	if filter.Group != "" {
		query = query.Where("group_name", filter.Group)
	}
	if code := strings.TrimSpace(filter.Code); code != "" {
		query = query.Where("UPPER(code) LIKE ? ESCAPE '!'", "%"+support.EscapeLike(strings.ToUpper(code))+"%")
	}
	if name := strings.TrimSpace(filter.Name); name != "" {
		query = query.Where("LOWER(name) LIKE LOWER(?) ESCAPE '!'", "%"+support.EscapeLike(name)+"%")
	}

	return query
}

var channelGroups = []string{"Virtual Account", "Bank Transfer", "QRIS", "E-Wallet", "Convenience Store", "Crypto", "Other"}

func ChannelGroups() []string {
	return slices.Clone(channelGroups)
}

func IsChannelGroup(group string) bool {
	return slices.Contains(channelGroups, group)
}

func importedChannelGroup(group string) string {
	group = strings.TrimSpace(group)
	if strings.EqualFold(group, "Bank") {
		return "Bank Transfer"
	}
	if strings.EqualFold(group, "E-Wallets") {
		return "E-Wallet"
	}
	for _, name := range channelGroups {
		if strings.EqualFold(name, group) {
			return name
		}
	}
	return "Other"
}

// Payable are the channels a member can pay amount with: active, gateway
// configured, limits fit.
func (r *ChannelService) Payable(amount uint64) []models.PaymentChannel {
	var rows []models.PaymentChannel
	_ = facades.Orm().Query().Where("is_active", true).OrderBy("sort_order").OrderBy("code").Get(&rows)
	out := rows[:0]
	for _, row := range rows {
		gateway, ok := FindPaymentGateway(row.Gateway)
		if ok && gateway.Configured() && ChannelAccepts(&row, amount) {
			out = append(out, row)
		}
	}

	return out
}

// ChannelAccepts reports whether a channel's limits take amount.
func ChannelAccepts(row *models.PaymentChannel, amount uint64) bool {
	return (row.MinAmount == 0 || amount >= row.MinAmount) && (row.MaxAmount == 0 || amount <= row.MaxAmount)
}

// ChannelFee is the display fee ("Rp 4.250 + 0.70%"; "" = free).
func ChannelFee(row *models.PaymentChannel) string {
	percent := strings.TrimSpace(row.FeePercent)
	hasPercent := percent != "" && strings.Trim(percent, "0.") != ""
	switch {
	case row.FeeFlat > 0 && hasPercent:
		return support.FormatIDR(row.FeeFlat) + " + " + percent + "%"
	case row.FeeFlat > 0:
		return support.FormatIDR(row.FeeFlat)
	case hasPercent:
		return percent + "%"
	}

	return ""
}

// Find loads one channel by id.
func (r *ChannelService) Find(id uint) (*models.PaymentChannel, error) {
	var row models.PaymentChannel
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&row); err != nil {
		return nil, ErrChannelNotFound
	}

	return &row, nil
}

// FindByCode loads one channel by our code.
func (r *ChannelService) FindByCode(code string) (*models.PaymentChannel, error) {
	var row models.PaymentChannel
	if err := facades.Orm().Query().Where("code", strings.ToUpper(strings.TrimSpace(code))).FirstOrFail(&row); err != nil {
		return nil, ErrChannelNotFound
	}

	return &row, nil
}

// Validate checks the form. Field → lang key.
func (r *ChannelService) Validate(input ChannelInput, existing *models.PaymentChannel) map[string]string {
	errs := map[string]string{}
	code := strings.ToUpper(strings.TrimSpace(input.Code))
	if existing != nil {
		code = existing.Code // fixed once created
	}
	switch {
	case !channelCodePattern.MatchString(code):
		errs["code"] = "billing.errors.channel_code"
	default:
		query := facades.Orm().Query().Model(&models.PaymentChannel{}).Where("code", code)
		if existing != nil {
			query = query.Where("id <> ?", existing.ID)
		}
		if taken, _ := query.Count(); taken > 0 {
			errs["code"] = "billing.errors.channel_code_taken"
		}
	}
	if name := strings.TrimSpace(input.Name); name == "" || utf8.RuneCountInString(name) > 100 {
		errs["name"] = "billing.errors.name"
	}
	if utf8.RuneCountInString(input.Description) > 500 {
		errs["description"] = "billing.errors.description"
	}
	if !IsChannelGroup(strings.TrimSpace(input.Group)) {
		errs["group"] = "billing.errors.channel_group"
	}
	if _, ok := FindPaymentGateway(input.Gateway); !ok {
		errs["gateway"] = "billing.errors.channel_gateway"
	}
	if gatewayCode := strings.TrimSpace(input.GatewayCode); gatewayCode == "" || len(gatewayCode) > 60 {
		errs["gateway_code"] = "billing.errors.channel_gateway_code"
	}
	if percent := strings.TrimSpace(input.FeePercent); percent != "" && !channelPercentPattern.MatchString(percent) {
		errs["fee_percent"] = "billing.errors.channel_percent"
	}
	if input.FeeMax > 0 && input.FeeMin > input.FeeMax {
		errs["fee_max"] = "billing.errors.channel_limits"
	}
	if input.MaxAmount > 0 && input.MinAmount > input.MaxAmount {
		errs["max_amount"] = "billing.errors.channel_limits"
	}
	if input.ExpiryMin < 0 || input.ExpiryMin > 10080 || input.ExpiryMax < 0 || input.ExpiryMax > 10080 {
		errs["expiry_max"] = "billing.errors.channel_expiry"
	} else if input.ExpiryMax > 0 && input.ExpiryMin > input.ExpiryMax {
		errs["expiry_max"] = "billing.errors.channel_limits"
	}
	if input.IconUpload != nil {
		if _, problem := support.SniffImage(input.IconUpload, ChannelIconMaxBytes); problem != "" {
			errs["icon"] = "billing.errors.channel_icon_file"
		}
	} else if icon := strings.TrimSpace(input.Icon); icon != "" && !strings.HasPrefix(icon, "data:image/") {
		parsed, err := url.Parse(icon)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || len(icon) > 500 {
			errs["icon"] = "billing.errors.channel_icon"
		}
	}

	return errs
}

// Create stores a channel (the input must have passed Validate).
func (r *ChannelService) Create(input ChannelInput) (*models.PaymentChannel, error) {
	row := models.PaymentChannel{}
	r.fill(&row, input)
	if err := facades.Orm().Query().Create(&row); err != nil {
		return nil, fmt.Errorf("create payment channel: %w", err)
	}

	return &row, nil
}

// Update saves the form.
func (r *ChannelService) Update(row *models.PaymentChannel, input ChannelInput) error {
	r.fill(row, input)
	// An update, never Save: Save inserts the row again when it was deleted
	// meanwhile.
	if _, err := facades.Orm().Query().Model(&models.PaymentChannel{}).Where("id", row.ID).Update(map[string]any{
		"name": row.Name, "group_name": row.GroupName, "description": row.Description,
		"gateway": row.Gateway, "gateway_code": row.GatewayCode,
		"fee_flat": row.FeeFlat, "fee_percent": row.FeePercent, "fee_min": row.FeeMin, "fee_max": row.FeeMax,
		"min_amount": row.MinAmount, "max_amount": row.MaxAmount, "expiry_min": row.ExpiryMin, "expiry_max": row.ExpiryMax,
		"icon": row.Icon, "sort_order": row.SortOrder, "is_active": row.IsActive,
		"updated_at": carbon.NewDateTime(carbon.Now()),
	}); err != nil {
		return fmt.Errorf("update payment channel: %w", err)
	}

	return nil
}

// SetActive switches a channel on or off (maintenance).
func (r *ChannelService) SetActive(row *models.PaymentChannel, active bool) error {
	row.IsActive = active
	if _, err := facades.Orm().Query().Model(&models.PaymentChannel{}).Where("id", row.ID).Update("is_active", active); err != nil {
		return fmt.Errorf("switch payment channel: %w", err)
	}

	return nil
}

// Delete removes a channel (invoices keep the code they were paid with).
func (r *ChannelService) Delete(row *models.PaymentChannel) error {
	if _, err := facades.Orm().Query().Where("id", row.ID).Delete(&models.PaymentChannel{}); err != nil {
		return fmt.Errorf("delete payment channel: %w", err)
	}

	return nil
}

// Import adds the gateway's channels whose code we do not have yet (our
// code = the gateway's code), switched on. Existing channels are left
// alone, so a channel routed elsewhere is never taken back.
func (r *ChannelService) Import(gatewayName string) (int, error) {
	gateway, ok := FindPaymentGateway(gatewayName)
	if !ok {
		return 0, ErrBillingChannel
	}
	channels, err := gateway.Channels()
	if err != nil {
		return 0, err
	}
	created := 0
	for i, channel := range channels {
		if _, err := r.FindByCode(channel.Code); err == nil {
			continue
		}
		input := ChannelInput{
			Code: channel.Code, Name: channel.Name, Group: importedChannelGroup(channel.Group), Gateway: gatewayName, GatewayCode: channel.Code,
			FeeFlat: channel.FeeFlat, FeePercent: channel.FeePercent, MinAmount: channel.MinAmount, MaxAmount: channel.MaxAmount,
			Icon: channel.Icon, SortOrder: 100 + i, Active: true,
		}
		if len(r.Validate(input, nil)) > 0 {
			input.Icon = "" // keep the channel, drop an unusable icon
			if len(r.Validate(input, nil)) > 0 {
				continue
			}
		}
		if _, err := r.Create(input); err == nil {
			created++
		}
	}

	return created, nil
}

func (r *ChannelService) fill(row *models.PaymentChannel, input ChannelInput) {
	if row.ID == 0 {
		row.Code = strings.ToUpper(strings.TrimSpace(input.Code)) // fixed once created
	}
	row.Name, row.GroupName = strings.TrimSpace(input.Name), strings.TrimSpace(input.Group)
	row.Description = optional(strings.TrimSpace(input.Description))
	row.Gateway, row.GatewayCode = input.Gateway, strings.TrimSpace(input.GatewayCode)
	row.FeeFlat, row.FeePercent = input.FeeFlat, orFallback(strings.TrimSpace(input.FeePercent), "0")
	row.FeeMin, row.FeeMax = input.FeeMin, input.FeeMax
	row.MinAmount, row.MaxAmount = input.MinAmount, input.MaxAmount
	row.ExpiryMin, row.ExpiryMax = input.ExpiryMin, input.ExpiryMax
	if input.IconUpload != nil {
		mime, _ := support.SniffImage(input.IconUpload, ChannelIconMaxBytes)
		icon := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(input.IconUpload)
		row.Icon = &icon
	} else {
		row.Icon = optional(strings.TrimSpace(input.Icon))
	}
	row.SortOrder, row.IsActive = input.SortOrder, input.Active
}

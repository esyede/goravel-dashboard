package services

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
)

// News: announcements admins publish for every member (D23). An article is
// a draft (published_at NULL), scheduled (published_at in the future) or
// published. Members only ever see published ones; opening one records the
// reader once (news_reads) and bumps the views counter.

var ErrNewsNotFound = errors.New("news.not_found")

const (
	NewsTitleMax = 200
	NewsBodyMax  = 20000

	NewsDraft     = "draft"
	NewsScheduled = "scheduled"
	NewsPublished = "published"

	// newsTimeLayout is the <input type="datetime-local"> value.
	newsTimeLayout = "2006-01-02T15:04"
)

// NewsInput is the admin form. PublishedAt is the datetime-local value
// (app timezone); empty while publishing means "now".
type NewsInput struct {
	Title       string
	Body        string
	Publish     bool
	PublishedAt string
}

// NewsFilter narrows the admin list.
type NewsFilter struct {
	Status string // "" (all) | draft | scheduled | published
	Query  string
}

type NewsService struct{}

func NewNewsService() *NewsService {
	return &NewsService{}
}

// NewsStatus is draft, scheduled or published.
func NewsStatus(row *models.News) string {
	switch {
	case row.PublishedAt == nil:
		return NewsDraft
	case row.PublishedAt.Gt(carbon.Now()):
		return NewsScheduled
	}

	return NewsPublished
}

// FormatNewsTime renders published_at for the datetime-local input.
func FormatNewsTime(at *carbon.DateTime) string {
	if at == nil {
		return ""
	}

	return at.Copy().SetTimezone(facades.Config().GetString("app.timezone")).StdTime().Format(newsTimeLayout)
}

// Validate checks the form and returns field → lang key.
func (r *NewsService) Validate(input NewsInput) map[string]string {
	errs := map[string]string{}
	title := strings.TrimSpace(input.Title)
	switch {
	case title == "":
		errs["title"] = "news.errors.title_required"
	case utf8.RuneCountInString(title) > NewsTitleMax:
		errs["title"] = "news.errors.title_too_long"
	}
	body := strings.TrimSpace(input.Body)
	switch {
	case body == "":
		errs["body"] = "news.errors.body_required"
	case utf8.RuneCountInString(body) > NewsBodyMax:
		errs["body"] = "news.errors.body_too_long"
	}
	if input.Publish && strings.TrimSpace(input.PublishedAt) != "" && r.parseTime(input.PublishedAt) == nil {
		errs["published_at"] = "news.errors.published_at"
	}

	return errs
}

// List is one admin page of articles, newest first, and the total.
func (r *NewsService) List(filter NewsFilter, limit, offset int) ([]models.News, int64) {
	query := facades.Orm().Query().Model(&models.News{})
	now := carbon.NewDateTime(carbon.Now())
	switch filter.Status {
	case NewsDraft:
		query = query.WhereNull("published_at")
	case NewsScheduled:
		query = query.Where("published_at > ?", now)
	case NewsPublished:
		query = query.Where("published_at <= ?", now)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		query = query.Where("LOWER(title) LIKE LOWER(?) ESCAPE '!'", "%"+escapeNewsLike(q)+"%")
	}

	total, _ := query.Count()
	var rows []models.News
	_ = query.OrderByDesc("id").Limit(limit).Offset(offset).Get(&rows)

	return rows, total
}

// Published is one page of what members see: newest publication first.
func (r *NewsService) Published(limit, offset int) []models.News {
	var rows []models.News
	_ = facades.Orm().Query().Where("published_at <= ?", carbon.NewDateTime(carbon.Now())).
		OrderByDesc("published_at").OrderByDesc("id").Limit(limit).Offset(offset).Get(&rows)

	return rows
}

// PublishedCount counts the articles members can see.
func (r *NewsService) PublishedCount() int64 {
	count, _ := facades.Orm().Query().Model(&models.News{}).Where("published_at <= ?", carbon.NewDateTime(carbon.Now())).Count()

	return count
}

// Find loads any article (admin).
func (r *NewsService) Find(id uint) (*models.News, error) {
	var row models.News
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&row); err != nil {
		return nil, ErrNewsNotFound
	}

	return &row, nil
}

// FindPublished loads an article members may read (drafts and scheduled
// ones are not found).
func (r *NewsService) FindPublished(id uint) (*models.News, error) {
	row, err := r.Find(id)
	if err != nil || NewsStatus(row) != NewsPublished {
		return nil, ErrNewsNotFound
	}

	return row, nil
}

// Create stores an article written by admin. The input must have passed
// Validate.
func (r *NewsService) Create(admin *models.Admin, input NewsInput) (*models.News, error) {
	row := models.News{}
	if admin != nil {
		row.CreatedBy = &admin.ID
	}
	r.fill(&row, input)
	if err := facades.Orm().Query().Create(&row); err != nil {
		return nil, fmt.Errorf("create news: %w", err)
	}

	return &row, nil
}

// Update saves the form.
func (r *NewsService) Update(row *models.News, input NewsInput) error {
	r.fill(row, input)
	if err := facades.Orm().Query().Save(row); err != nil {
		return fmt.Errorf("update news: %w", err)
	}

	return nil
}

// Delete removes the article and its read marks (cascade).
func (r *NewsService) Delete(row *models.News) error {
	if _, err := facades.Orm().Query().Where("news_id", row.ID).Delete(&models.NewsRead{}); err != nil {
		return fmt.Errorf("delete news reads: %w", err)
	}
	if _, err := facades.Orm().Query().Where("id", row.ID).Delete(&models.News{}); err != nil {
		return fmt.Errorf("delete news: %w", err)
	}

	return nil
}

// RecordRead counts user as a reader of row, once. It reports whether this
// was their first read.
func (r *NewsService) RecordRead(row *models.News, user *models.User) bool {
	if user == nil {
		return false
	}
	seen, _ := facades.Orm().Query().Model(&models.NewsRead{}).Where("news_id", row.ID).Where("user_id", user.ID).Count()
	if seen > 0 {
		return false
	}
	// A concurrent first read loses on the unique index and is not counted.
	if err := facades.Orm().Query().Create(&models.NewsRead{NewsID: row.ID, UserID: user.ID}); err != nil {
		return false
	}
	if _, err := facades.Orm().Query().Exec("UPDATE news SET views = views + 1 WHERE id = ?", row.ID); err != nil {
		facades.Log().Error(fmt.Sprintf("news views: %v", err))
		return true
	}
	row.Views++

	return true
}

// ReadIDs returns which of ids user has opened.
func (r *NewsService) ReadIDs(user *models.User, ids []uint) map[uint]bool {
	read := map[uint]bool{}
	if user == nil || len(ids) == 0 {
		return read
	}
	var rows []models.NewsRead
	_ = facades.Orm().Query().Where("user_id", user.ID).WhereIn("news_id", toAny(ids)).Get(&rows)
	for _, row := range rows {
		read[row.NewsID] = true
	}

	return read
}

// Neighbors are the published articles just before (older) and after
// (newer) row, nil when there is none.
func (r *NewsService) Neighbors(row *models.News) (older, newer *models.News) {
	if row.PublishedAt == nil {
		return nil, nil
	}
	var before, after models.News
	if err := facades.Orm().Query().Where("published_at < ?", row.PublishedAt).
		OrderByDesc("published_at").OrderByDesc("id").First(&before); err == nil && before.ID != 0 {
		older = &before
	}
	if err := facades.Orm().Query().Where("published_at > ?", row.PublishedAt).Where("published_at <= ?", carbon.NewDateTime(carbon.Now())).
		OrderBy("published_at").OrderBy("id").First(&after); err == nil && after.ID != 0 {
		newer = &after
	}

	return older, newer
}

// NewsReadingMinutes estimates reading time at 200 words a minute (min 1).
func NewsReadingMinutes(body string) int {
	return max(1, (len(strings.Fields(body))+199)/200)
}

// NewsExcerpt is the start of body on one line, cut at a word boundary.
func NewsExcerpt(body string, limit int) string {
	text := strings.Join(strings.Fields(body), " ")
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	cut := string([]rune(text)[:limit])
	if i := strings.LastIndex(cut, " "); i > limit/2 {
		cut = cut[:i]
	}

	// Never end inside an emoji sequence (👨‍👩‍👧, 👍🏽, ❤️): drop trailing
	// joiners, variation selectors, skin-tone modifiers and joined parts.
	for {
		runes := []rune(cut)
		n := len(runes)
		if n == 0 || !(emojiPart(runes[n-1]) || (n >= 2 && runes[n-2] == 0x200d)) {
			break
		}
		cut = string(runes[:n-1])
	}

	return strings.TrimRight(cut, " ,.;:") + "…"
}

// emojiPart: zero-width joiner, variation selector-16, skin-tone modifier.
func emojiPart(c rune) bool {
	return c == 0x200d || c == 0xfe0f || (c >= 0x1f3fb && c <= 0x1f3ff)
}

func (r *NewsService) fill(row *models.News, input NewsInput) {
	row.Title = strings.TrimSpace(input.Title)
	row.Body = strings.TrimSpace(strings.ReplaceAll(input.Body, "\r\n", "\n"))
	if !input.Publish {
		row.PublishedAt = nil
		return
	}
	if at := r.parseTime(input.PublishedAt); at != nil {
		row.PublishedAt = at
	} else if row.PublishedAt == nil {
		// Whole seconds: timestamp(0) rounds, and a value rounded up would
		// read as "scheduled" for that fraction of a second.
		row.PublishedAt = carbon.NewDateTime(carbon.Now().StartOfSecond())
	}
}

func (r *NewsService) parseTime(value string) *carbon.DateTime {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	parsed := carbon.ParseByLayout(value, newsTimeLayout, facades.Config().GetString("app.timezone"))
	if parsed.Error != nil || !parsed.IsValid() {
		return nil
	}

	return carbon.NewDateTime(parsed)
}

func escapeNewsLike(value string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value)
}

func toAny(ids []uint) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}

	return out
}

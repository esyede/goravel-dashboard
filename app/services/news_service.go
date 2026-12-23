package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/orm"
	translationcontract "github.com/goravel/framework/contracts/translation"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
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
// (display timezone); empty while publishing means "now".
type NewsInput struct {
	Title       string
	Body        string
	Format      string // text (default) | html (rich-text editor)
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

	return support.InZone(support.AppZone(), at.Carbon).StdTime().Format(newsTimeLayout)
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
	format := NewsFormatText
	if input.Format == NewsFormatHTML {
		format = NewsFormatHTML
	}
	plain := strings.TrimSpace(NewsPlainText(input.Body, format))
	switch {
	case plain == "" && !hasImage.MatchString(input.Body):
		errs["body"] = "news.errors.body_required"
	case utf8.RuneCountInString(plain) > NewsBodyMax || len(input.Body) > 5*NewsBodyMax:
		errs["body"] = "news.errors.body_too_long"
	}
	if input.Publish && strings.TrimSpace(input.PublishedAt) != "" && r.parseTime(input.PublishedAt) == nil {
		errs["published_at"] = "news.errors.published_at"
	}

	return errs
}

// newsNow is "now" for published_at comparisons, in whole seconds like
// every stored published_at: SQLite compares the times as RFC 3339 text,
// where "…16Z" sorts after "…16.9Z" and an article published this second
// would read as scheduled.
func newsNow() *carbon.DateTime {
	return carbon.NewDateTime(carbon.Now().StartOfSecond())
}

// List is one admin page of articles, newest first, and the total.
func (r *NewsService) List(filter NewsFilter, limit, offset int) ([]models.News, int64) {
	query := facades.Orm().Query().Model(&models.News{})
	now := newsNow()
	switch filter.Status {
	case NewsDraft:
		query = query.WhereNull("published_at")
	case NewsScheduled:
		query = query.Where("published_at > ?", now)
	case NewsPublished:
		query = query.Where("published_at <= ?", now)
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		query = query.Where("LOWER(title) LIKE LOWER(?) ESCAPE '!'", "%"+support.EscapeLike(q)+"%")
	}

	total, err := query.Count()
	if err != nil {
		facades.Log().Error("count news: " + err.Error())
	}
	var rows []models.News
	if err := query.OrderByDesc("id").Limit(limit).Offset(offset).Get(&rows); err != nil {
		facades.Log().Error("list news: " + err.Error())
	}

	return rows, total
}

// Published is one page of what members see: newest publication first.
func (r *NewsService) Published(limit, offset int) ([]models.News, error) {
	var rows []models.News
	err := facades.Orm().Query().Where("published_at <= ?", newsNow()).
		OrderByDesc("published_at").OrderByDesc("id").Limit(limit).Offset(offset).Get(&rows)

	return rows, err
}

// Latest is the dashboard's newest published articles (cached; see
// content_cache.go). The entry also carries when the next scheduled article
// goes live and is dropped from then on, so it shows up on time.
//
// The cached bodies are plain-text excerpts (Format text), not the full
// articles: every dashboard view decodes the entry, so it stays small and
// the HTML is stripped once per cache fill instead of on every view.
func (r *NewsService) Latest(limit int) []models.News {
	type entry struct {
		Rows  []models.News
		Until time.Time // next scheduled publication (zero = none)
	}
	load := func() (any, error) {
		// Cache the most a dashboard can ask for, so changing the count on
		// Settings › Features › News needs no cache flush.
		rows, err := r.Published(newsDashboardMax, 0)
		if err != nil {
			return nil, err
		}
		value := entry{Rows: rows}
		for i := range value.Rows {
			value.Rows[i].Body = NewsExcerpt(NewsRowPlain(&value.Rows[i]), newsExcerptCache)
			value.Rows[i].Format = NewsFormatText
		}
		var next models.News
		if err := facades.Orm().Query().Where("published_at > ?", newsNow()).OrderBy("published_at").First(&next); err != nil {
			return nil, err
		} else if next.ID != 0 && next.PublishedAt != nil {
			value.Until = next.PublishedAt.StdTime()
		}

		return value, nil
	}

	var cached entry
	key := contentKey(newsCacheKey)
	err := rememberJSON(key, newsCacheTTL, load, &cached)
	if err == nil && !cached.Until.IsZero() && !carbon.Now().StdTime().Before(cached.Until) {
		facades.Cache().Forget(key)
		cached = entry{}
		err = rememberJSON(key, newsCacheTTL, load, &cached)
	}
	if err != nil {
		facades.Log().Error(fmt.Sprintf("latest news: %v", err))
	}
	if len(cached.Rows) > limit {
		cached.Rows = cached.Rows[:limit]
	}

	return cached.Rows
}

// newsDashboardMax is the largest news.dashboard_count.
const newsDashboardMax = 20

// DashboardNewsCount is how many articles the member dashboard pages
// through (Settings › Features › News).
func DashboardNewsCount() int {
	return NewSettingsService().Int(nil, "news.dashboard_count")
}

// PublishedCount counts the articles members can see.
func (r *NewsService) PublishedCount() int64 {
	count, err := facades.Orm().Query().Model(&models.News{}).Where("published_at <= ?", newsNow()).Count()
	if err != nil {
		facades.Log().Error("count news: " + err.Error())
	}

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
	created := false
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		// A double submit gets the first article back: a second one would
		// be announced to every member again.
		if admin != nil {
			if err := lockAdmin(tx, admin.ID); err != nil {
				return err
			}
			var earlier models.News
			if err := tx.Where("created_by", admin.ID).Where("title", row.Title).Where("created_at >= ?", doubleSubmitSince()).
				First(&earlier); err == nil && earlier.ID != 0 {
				row = earlier
				return nil
			}
		}
		created = true
		return tx.Create(&row)
	})
	if err != nil {
		return nil, fmt.Errorf("create news: %w", err)
	}
	if created {
		ForgetContentCache()
	}

	return &row, nil
}

// Update saves the form. Only the form's columns are written: a full-row
// save would put back the view count and notification state read before
// the edit, losing views counted meanwhile or undoing news:notify.
func (r *NewsService) Update(row *models.News, input NewsInput) error {
	r.fill(row, input)
	if _, err := facades.Orm().Query().Model(&models.News{}).Where("id", row.ID).Update(map[string]any{
		"title": row.Title, "body": row.Body, "format": row.Format, "published_at": row.PublishedAt,
		"updated_at": carbon.NewDateTime(carbon.Now()),
	}); err != nil {
		return fmt.Errorf("update news: %w", err)
	}
	ForgetContentCache()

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
	ForgetContentCache()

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
	if err := facades.Orm().Query().Where("user_id", user.ID).WhereIn("news_id", toAny(ids)).Get(&rows); err != nil {
		facades.Log().Error("news reads: " + err.Error())
	}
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
	// Same order as the list (published_at, then id): articles published
	// in the same second are neighbours too, not skipped.
	var before, after models.News
	if err := facades.Orm().Query().Where("(published_at < ? OR (published_at = ? AND id < ?))", row.PublishedAt, row.PublishedAt, row.ID).
		OrderByDesc("published_at").OrderByDesc("id").First(&before); err != nil {
		facades.Log().Error("older news: " + err.Error())
	} else if before.ID != 0 {
		older = &before
	}
	if err := facades.Orm().Query().Where("(published_at > ? OR (published_at = ? AND id > ?))", row.PublishedAt, row.PublishedAt, row.ID).
		Where("published_at <= ?", newsNow()).
		OrderBy("published_at").OrderBy("id").First(&after); err != nil {
		facades.Log().Error("newer news: " + err.Error())
	} else if after.ID != 0 {
		newer = &after
	}

	return older, newer
}

// newsExcerptCache is the plain-text length kept per cached dashboard
// article (cards cut it further).
const newsExcerptCache = 400

// newsNotifyBatch is how many notifications one insert writes.
const newsNotifyBatch = 500

// newsNotifyLease is how long a run holds an article between batches;
// past it (the run died) another run continues from the cursor.
const newsNotifyLease = 5 * time.Minute

// NotifyDue announces every article whose publication time has come and
// that members were not told about yet: one in-app notification per
// onboarded, active member, in their locale. Nothing is stored while the
// news or notifications feature is off; the article still counts as
// handled. Returns how many articles were announced and how many
// notifications were written.
//
// An article is taken with a lease (an atomic UPDATE), so concurrent runs
// on several instances never work on the same one. Its notifications are
// then written a batch per transaction, each batch committing the member
// cursor with it: a crash loses at most the batch in flight, the next run
// resumes after the cursor, and no transaction (on SQLite: the write
// lock) is held for the whole member list.
func (r *NewsService) NotifyDue() (int, int, error) {
	now := newsNow()
	var due []models.News
	if err := facades.Orm().Query().Where("published_at <= ?", now).WhereNull("notified_at").OrderBy("published_at").Limit(20).Get(&due); err != nil {
		return 0, 0, fmt.Errorf("due news: %w", err)
	}

	articles, written := 0, 0
	notifying := FeatureEnabled(nil, FeatureNews) && FeatureEnabled(nil, FeatureNotifications)
	for i := range due {
		taken, cursor, err := r.leaseNews(due[i].ID)
		if err != nil {
			return articles, written, err
		}
		if !taken {
			continue // another run is on it
		}
		count := 0
		if notifying {
			count, err = r.notifyMembers(&due[i], cursor)
			if errors.Is(err, errNewsLeaseLost) {
				written += count // the run that took over finishes it
				continue
			}
			if err != nil {
				return articles, written + count, err
			}
		}
		// Still published: one moved back to draft is told about again when
		// it goes out.
		if _, err := facades.Orm().Query().Table("news").Where("id", due[i].ID).Where("published_at <= ?", newsNow()).
			Update(map[string]any{"notified_at": carbon.NewDateTime(carbon.Now()), "notify_lease_until": nil}); err != nil {
			return articles, written + count, fmt.Errorf("finish news %d: %w", due[i].ID, err)
		}
		articles++
		written += count
	}

	return articles, written, nil
}

// leaseNews takes article id for newsNotifyLease unless another run holds
// it; cursor is the last member already notified.
func (r *NewsService) leaseNews(id uint) (bool, uint, error) {
	now := carbon.Now()
	leased, err := facades.Orm().Query().Table("news").Where("id", id).Where("published_at <= ?", newsNow()).WhereNull("notified_at").
		Where(func(q orm.Query) orm.Query {
			return q.WhereNull("notify_lease_until").OrWhere("notify_lease_until < ?", carbon.NewDateTime(now))
		}).
		Update("notify_lease_until", carbon.NewDateTime(now.Copy().AddSeconds(int(newsNotifyLease.Seconds()))))
	if err != nil {
		return false, 0, fmt.Errorf("lease news %d: %w", id, err)
	}
	if leased.RowsAffected == 0 {
		return false, 0, nil
	}
	var progress struct{ NotifyCursor uint }
	if err := facades.Orm().Query().Table("news").Select("notify_cursor").Where("id", id).First(&progress); err != nil {
		return false, 0, fmt.Errorf("news %d cursor: %w", id, err)
	}

	return true, progress.NotifyCursor, nil
}

// notifyMembers writes the notification of row to every onboarded, active
// member after cursor, a batch per transaction (members walked by id).
func (r *NewsService) notifyMembers(row *models.News, cursor uint) (int, error) {
	data, err := json.Marshal(map[string]any{"url": fmt.Sprintf("/news/%d", row.ID)})
	if err != nil {
		return 0, err
	}
	lang := facades.Lang(context.Background())
	texts := map[string][2]string{}
	text := func(locale string) [2]string {
		if t, ok := texts[locale]; ok {
			return t
		}
		option := translationcontract.Option{Locale: locale, Replace: map[string]string{"title": row.Title}}
		t := [2]string{lang.Get("notification.news.published.title", option), NewsExcerpt(NewsRowPlain(row), 120)}
		texts[locale] = t
		return t
	}

	written := 0
	for {
		var members []models.User
		if err := facades.Orm().Query().Select("id", "locale").Where("id > ?", cursor).
			WhereNull("suspended_at").WhereNotNull("terms_accepted_at").
			OrderBy("id").Limit(newsNotifyBatch).Get(&members); err != nil {
			return written, fmt.Errorf("news members: %w", err)
		}
		if len(members) == 0 {
			return written, nil
		}
		batch := make([]models.Notification, 0, len(members))
		for _, member := range members {
			t := text(member.Locale)
			batch = append(batch, models.Notification{UserID: member.ID, Type: "news.published", Title: t[0], Body: t[1], Data: models.JSON(data)})
		}
		next := members[len(members)-1].ID
		if err := facades.Orm().Transaction(func(tx orm.Query) error {
			// The cursor moves with the batch, and only while this run still
			// holds the article: a run that lost its lease (stalled past it)
			// writes nothing more. An article moved back to draft or to a
			// later time stops here too, and resumes from this cursor when it
			// goes out.
			moved, err := tx.Table("news").Where("id", row.ID).Where("notify_cursor", cursor).Where("published_at <= ?", newsNow()).
				Update(map[string]any{
					"notify_cursor":      next,
					"notify_lease_until": carbon.NewDateTime(carbon.Now().AddSeconds(int(newsNotifyLease.Seconds()))),
				})
			if err != nil {
				return err
			}
			if moved.RowsAffected == 0 {
				return errNewsLeaseLost
			}

			return tx.Create(&batch)
		}); err != nil {
			if errors.Is(err, errNewsLeaseLost) {
				return written, err
			}
			return written, fmt.Errorf("news notifications: %w", err)
		}
		written += len(batch)
		cursor = next
	}
}

var errNewsLeaseLost = errors.New("news notify: another run took the article over")

// NewsNotifySummary is the command's log line.
func NewsNotifySummary(articles, notified int) string {
	return fmt.Sprintf("announced %d article(s), %d notification(s)", articles, notified)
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
	if input.Format == NewsFormatHTML {
		row.Body, row.Format = SanitizeNewsHTML(input.Body), NewsFormatHTML
	} else {
		row.Body, row.Format = strings.TrimSpace(strings.ReplaceAll(input.Body, "\r\n", "\n")), NewsFormatText
	}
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
	// Typed by an admin in the app's display timezone; stored in UTC.
	return support.StoredTime(support.ParseInZone(support.AppZone(), value, newsTimeLayout))
}

func toAny(ids []uint) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}

	return out
}

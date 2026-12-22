package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/models"
	"goravel/app/support"
)

// Banners: admin-managed slides of the member dashboard carousel (D22).
// Images are not secret (every member sees them), so they are stored as-is
// in the banners folder of the uploads disk (storage.go) with a random name;
// a replaced image gets a new name, which makes the image URL safe to cache.

var ErrBannerNotFound = errors.New("banners.not_found")

const (
	BannerTitleMax = 150
	BannerLinkMax  = 500
)

// BannerInput is the admin form. Image nil keeps the current image (edit).
type BannerInput struct {
	Title     string
	LinkURL   string
	SortOrder int
	Active    bool
	Image     []byte
}

type BannerService struct{}

func NewBannerService() *BannerService {
	return &BannerService{}
}

// All lists every banner in display order (admin).
func (r *BannerService) All() []models.Banner {
	var rows []models.Banner
	_ = facades.Orm().Query().OrderBy("sort_order").OrderBy("id").Get(&rows)

	return rows
}

// BannerFilter narrows the admin list.
type BannerFilter struct {
	Status string // "" | active | hidden
	Query  string
}

// List is one admin page of banners in display order, and the total.
func (r *BannerService) List(filter BannerFilter, limit, offset int) ([]models.Banner, int64) {
	query := func() orm.Query {
		q := facades.Orm().Query().Model(&models.Banner{})
		switch filter.Status {
		case "active":
			q = q.Where("is_active", true)
		case "hidden":
			q = q.Where("is_active", false)
		}
		if text := strings.TrimSpace(filter.Query); text != "" {
			q = q.Where("LOWER(title) LIKE LOWER(?) ESCAPE '!'", "%"+support.EscapeLike(text)+"%")
		}
		return q
	}
	total, _ := query().Count()
	var rows []models.Banner
	_ = query().OrderBy("sort_order").OrderBy("id").Limit(limit).Offset(offset).Get(&rows)

	return rows, total
}

// Active lists the banners members see, in display order (cached; see
// content_cache.go).
func (r *BannerService) Active() []models.Banner {
	var rows []models.Banner
	err := rememberJSON(contentKey(bannersCacheKey), bannersCacheTTL, func() (any, error) {
		var fresh []models.Banner
		err := facades.Orm().Query().Where("is_active", true).OrderBy("sort_order").OrderBy("id").Get(&fresh)

		return fresh, err
	}, &rows)
	if err != nil {
		facades.Log().Error(fmt.Sprintf("active banners: %v", err))
	}

	return rows
}

// Find loads one banner by id.
func (r *BannerService) Find(id uint) (*models.Banner, error) {
	var row models.Banner
	if err := facades.Orm().Query().Where("id", id).FirstOrFail(&row); err != nil {
		return nil, ErrBannerNotFound
	}

	return &row, nil
}

// Validate checks the form and returns field → lang key. requireImage is
// true when creating (an edit may keep the current image).
func (r *BannerService) Validate(input BannerInput, requireImage bool) map[string]string {
	errs := map[string]string{}
	title := strings.TrimSpace(input.Title)
	switch {
	case title == "":
		errs["title"] = "banners.errors.title_required"
	case utf8.RuneCountInString(title) > BannerTitleMax:
		errs["title"] = "banners.errors.title_too_long"
	}
	if link := strings.TrimSpace(input.LinkURL); link != "" && !ValidBannerLink(link) {
		errs["link_url"] = "banners.errors.link_invalid"
	}
	if input.SortOrder < 0 || input.SortOrder > 9999 {
		errs["sort_order"] = "banners.errors.sort_order"
	}
	if input.Image != nil || requireImage {
		if _, problem := SniffBannerImage(input.Image); problem != "" {
			errs["image"] = problem
		}
	}

	return errs
}

// ValidBannerLink accepts an absolute http(s) URL or a path inside the app
// ("/news/3"); never "//host", a javascript: URL, or whitespace/backslashes
// (browsers drop tabs and newlines and read "\\" as "/", which would turn
// "/\t/evil.example" into "//evil.example").
func ValidBannerLink(link string) bool {
	if len(link) > BannerLinkMax || strings.ContainsFunc(link, func(c rune) bool { return c <= ' ' || c == '\\' || c == 0x7f }) {
		return false
	}
	if strings.HasPrefix(link, "/") {
		return !strings.HasPrefix(link, "//")
	}
	parsed, err := url.Parse(link)

	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

// BannerImageMaxMB is the largest banner image (banners.image_max_mb); the
// too-large message and the form hint fill it into :mb.
func BannerImageMaxMB() int {
	return max(NewSettingsService().Int(nil, "banners.image_max_mb"), 1)
}

// SniffBannerImage checks size and the real content type (JPG, PNG or WebP).
// It returns the content type or a lang key.
func SniffBannerImage(data []byte) (string, string) {
	mime, problem := support.SniffImage(data, BannerImageMaxMB()<<20)
	if problem != "" {
		return "", bannerImageProblems[problem]
	}

	return mime, ""
}

var bannerImageProblems = map[string]string{
	support.ImageMissing:  "banners.errors.image_required",
	support.ImageTooLarge: "banners.errors.image_too_large",
	support.ImageBadType:  "banners.errors.image_type",
}

// Create stores a new banner. The input must have passed Validate. A
// double submit by admin (nil: seeders, tests) gets the first banner back,
// checked before its image is written.
func (r *BannerService) Create(admin *models.Admin, input BannerInput) (*models.Banner, error) {
	mime, problem := SniffBannerImage(input.Image)
	if problem != "" {
		return nil, errors.New(problem)
	}

	row := models.Banner{ImageMime: mime}
	r.fill(&row, input)
	name := ""
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		if admin != nil {
			if err := lockAdmin(tx, admin.ID); err != nil {
				return err
			}
			var earlier models.Banner
			if err := tx.Where("title", row.Title).Where("created_at >= ?", doubleSubmitSince()).
				First(&earlier); err == nil && earlier.ID != 0 {
				row = earlier
				return nil
			}
		}
		var err error
		if name, err = r.storeImage(input.Image); err != nil {
			return err
		}
		row.ImageFile = name
		if err := tx.Create(&row); err != nil {
			return fmt.Errorf("create banner: %w", err)
		}
		return nil
	})
	if err != nil {
		if name != "" {
			r.removeImage(name)
		}
		return nil, err
	}
	if name != "" {
		ForgetContentCache()
	}

	return &row, nil
}

// lockAdmin takes the admin row's lock inside tx: one admin's creates run
// one at a time, so a double submit sees the first row.
func lockAdmin(tx orm.Query, id uint) error {
	var admin models.Admin
	if err := tx.Where("id", id).LockForUpdate().First(&admin); err != nil {
		return fmt.Errorf("lock admin: %w", err)
	}

	return nil
}

// ErrBannerChanged: the banner was deleted, or its image replaced, since
// the form was read; nothing was saved.
var ErrBannerChanged = errors.New("banners.admin.changed")

// Update saves the form; a new image replaces (and deletes) the old one.
// Only the form's columns are written, and only over the image the form
// showed: a save from a stale form must not point the row at a deleted
// file, nor bring back a deleted banner.
func (r *BannerService) Update(row *models.Banner, input BannerInput) error {
	shown := row.ImageFile
	newImage := ""
	values := map[string]any{}
	if input.Image != nil {
		mime, problem := SniffBannerImage(input.Image)
		if problem != "" {
			return errors.New(problem)
		}
		name, err := r.storeImage(input.Image)
		if err != nil {
			return err
		}
		newImage = name
		values["image_file"], values["image_mime"] = name, mime
	}
	r.fill(row, input)
	values["title"], values["link_url"], values["sort_order"], values["is_active"] = row.Title, row.LinkURL, row.SortOrder, row.IsActive
	values["updated_at"] = carbon.NewDateTime(carbon.Now())

	result, err := facades.Orm().Query().Model(&models.Banner{}).Where("id", row.ID).Where("image_file", shown).Update(values)
	if err != nil || result.RowsAffected == 0 {
		r.removeImage(newImage)
		if err != nil {
			return fmt.Errorf("update banner: %w", err)
		}
		return ErrBannerChanged
	}
	ForgetContentCache()
	if newImage != "" {
		row.ImageFile, row.ImageMime = newImage, values["image_mime"].(string)
		r.removeImage(shown)
	}

	return nil
}

// Delete removes the banner and the image it holds now (not the one row
// was read with).
func (r *BannerService) Delete(row *models.Banner) error {
	image := ""
	err := facades.Orm().Transaction(func(tx orm.Query) error {
		var current models.Banner
		if err := tx.Where("id", row.ID).LockForUpdate().First(&current); err != nil {
			return err
		}
		image = current.ImageFile
		_, err := tx.Where("id", row.ID).Delete(&models.Banner{})
		return err
	})
	if err != nil {
		return fmt.Errorf("delete banner: %w", err)
	}
	ForgetContentCache()
	r.removeImage(image)

	return nil
}

// Image reads a banner's image and its content type.
func (r *BannerService) Image(row *models.Banner) ([]byte, string, error) {
	data, err := getUpload(BannerFolder, row.ImageFile)
	if err != nil {
		return nil, "", fmt.Errorf("read banner image: %w", err)
	}

	return data, row.ImageMime, nil
}

func (r *BannerService) fill(row *models.Banner, input BannerInput) {
	row.Title = strings.TrimSpace(input.Title)
	row.LinkURL = nil
	if link := strings.TrimSpace(input.LinkURL); link != "" {
		row.LinkURL = &link
	}
	row.SortOrder = input.SortOrder
	row.IsActive = input.Active
}

func (r *BannerService) storeImage(data []byte) (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("banner file name: %w", err)
	}
	name := hex.EncodeToString(random) + ".img"
	if err := putUpload(BannerFolder, name, data); err != nil {
		return "", fmt.Errorf("write banner image: %w", err)
	}

	return name, nil
}

func (r *BannerService) removeImage(name string) {
	deleteUpload(BannerFolder, name, "banner image")
}

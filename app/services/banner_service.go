package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/path"

	"goravel/app/models"
	"goravel/app/support"
)

// Banners: admin-managed slides of the member dashboard carousel (D22).
// Images are not secret (every member sees them), so they are stored as-is
// under storage/app/banners with a random name; a replaced image gets a new
// name, which makes the image URL safe to cache.

var ErrBannerNotFound = errors.New("banners.not_found")

const (
	BannerMaxImageBytes = 2 << 20
	BannerTitleMax      = 150
	BannerLinkMax       = 500
)

// BannerDir is where the images live.
var BannerDir = path.Storage("app/banners")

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
	err := rememberJSON(bannersCacheKey, bannersCacheTTL, func() (any, error) {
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

// SniffBannerImage checks size and the real content type (JPG, PNG or WebP).
// It returns the content type or a lang key.
func SniffBannerImage(data []byte) (string, string) {
	mime, problem := support.SniffImage(data, BannerMaxImageBytes)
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

// Create stores a new banner. The input must have passed Validate.
func (r *BannerService) Create(input BannerInput) (*models.Banner, error) {
	mime, problem := SniffBannerImage(input.Image)
	if problem != "" {
		return nil, errors.New(problem)
	}
	name, err := r.storeImage(input.Image)
	if err != nil {
		return nil, err
	}

	row := models.Banner{ImageFile: name, ImageMime: mime}
	r.fill(&row, input)
	if err := facades.Orm().Query().Create(&row); err != nil {
		r.removeImage(name)
		return nil, fmt.Errorf("create banner: %w", err)
	}
	ForgetContentCache()

	return &row, nil
}

// Update saves the form; a new image replaces (and deletes) the old one.
func (r *BannerService) Update(row *models.Banner, input BannerInput) error {
	oldImage := ""
	if input.Image != nil {
		mime, problem := SniffBannerImage(input.Image)
		if problem != "" {
			return errors.New(problem)
		}
		name, err := r.storeImage(input.Image)
		if err != nil {
			return err
		}
		oldImage, row.ImageFile, row.ImageMime = row.ImageFile, name, mime
	}

	r.fill(row, input)
	if err := facades.Orm().Query().Save(row); err != nil {
		if oldImage != "" {
			r.removeImage(row.ImageFile)
		}
		return fmt.Errorf("update banner: %w", err)
	}
	ForgetContentCache()
	r.removeImage(oldImage)

	return nil
}

// Delete removes the banner and its image.
func (r *BannerService) Delete(row *models.Banner) error {
	if _, err := facades.Orm().Query().Where("id", row.ID).Delete(&models.Banner{}); err != nil {
		return fmt.Errorf("delete banner: %w", err)
	}
	ForgetContentCache()
	r.removeImage(row.ImageFile)

	return nil
}

// Image reads a banner's image and its content type.
func (r *BannerService) Image(row *models.Banner) ([]byte, string, error) {
	data, err := os.ReadFile(filepath.Join(BannerDir, filepath.Base(row.ImageFile)))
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
	if err := os.MkdirAll(BannerDir, 0o755); err != nil {
		return "", fmt.Errorf("banner dir: %w", err)
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("banner file name: %w", err)
	}
	name := hex.EncodeToString(random) + ".img"
	if err := os.WriteFile(filepath.Join(BannerDir, name), data, 0o644); err != nil {
		return "", fmt.Errorf("write banner image: %w", err)
	}

	return name, nil
}

func (r *BannerService) removeImage(name string) {
	if name == "" {
		return
	}
	if err := os.Remove(filepath.Join(BannerDir, filepath.Base(name))); err != nil && !errors.Is(err, os.ErrNotExist) {
		facades.Log().Error(fmt.Sprintf("remove banner image: %v", err))
	}
}

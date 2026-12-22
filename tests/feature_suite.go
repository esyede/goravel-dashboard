package tests

import (
	"fmt"
	nethttp "net/http"
	"strings"

	testinghttp "github.com/goravel/framework/contracts/testing/http"
	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
)

// FeatureSuite is the base of the HTTP feature suites: testify's suite plus
// the app TestCase, with the helpers every suite needs (accounts, magic-link
// sign-in, requests, bodies). Suites embed it instead of suite.Suite +
// TestCase; a suite-specific variant (other User-Agent, other cookie
// handling) stays a method of that suite.
type FeatureSuite struct {
	suite.Suite
	TestCase
}

var tempDisks int

// TempDisk registers a fresh local disk in a temp dir (never mixing test
// files with storage/app) and returns its name and root.
func (s *FeatureSuite) TempDisk() (string, string) {
	root := s.T().TempDir()
	tempDisks++
	name := fmt.Sprintf("test_disk_%d", tempDisks)
	facades.Config().Add("filesystems.disks."+name, map[string]any{"driver": "local", "root": root})

	return name, root
}

// TempUploadDisk points uploads at a TempDisk and returns its root.
func (s *FeatureSuite) TempUploadDisk() string {
	name, root := s.TempDisk()
	services.UploadDisk = name

	return root
}

// User creates a member who has accepted the terms (onboarded).
func (s *FeatureSuite) User(name, email string) *models.User {
	user := &models.User{TermsAcceptedAt: carbon.NewDateTime(carbon.Now()), Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(user))

	return user
}

// QueueMails sends mail to the jobs table for the rest of the test (instead
// of delivering it) and returns a reader of the queued mails' payloads:
// recipient, subject and body.
func (s *FeatureSuite) QueueMails() func() []string {
	previous := facades.Config().GetString("queue.default")
	facades.Config().Add("queue.default", "database")
	s.T().Cleanup(func() { facades.Config().Add("queue.default", previous) })

	return func() []string {
		var payloads []string
		s.Require().Nil(facades.DB().Table("jobs").OrderBy("id").Pluck("payload", &payloads))

		return payloads
	}
}

// WithoutTable runs fn while the database cannot answer for table.
func (s *FeatureSuite) WithoutTable(table string, fn func()) {
	rename := func(from, to string) {
		_, err := facades.Orm().Query().Exec("ALTER TABLE " + from + " RENAME TO " + to)
		s.Require().Nil(err)
	}
	rename(table, table+"_gone")
	defer rename(table+"_gone", table)
	fn()
}

// Admin creates a platform admin.
func (s *FeatureSuite) Admin(name, email string) *models.Admin {
	admin := &models.Admin{Name: name, Email: email, Locale: "en"}
	s.Nil(facades.Orm().Query().Create(admin))

	return admin
}

// MemberLogin signs a member in through a magic link and returns the
// session cookie.
func (s *FeatureSuite) MemberLogin(email string) *nethttp.Cookie {
	raw, err := services.NewAuthService().RequestMagicLink(email)
	s.Require().Nil(err)

	return s.consume("/login/magic/" + raw)
}

// AdminLogin signs an admin in through a magic link and returns the session
// cookie.
func (s *FeatureSuite) AdminLogin(email string) *nethttp.Cookie {
	raw, err := services.NewAdminAuthService().RequestMagicLink(email)
	s.Require().Nil(err)

	return s.consume("/admin/login/magic/" + raw)
}

func (s *FeatureSuite) consume(uri string) *nethttp.Cookie {
	res := s.ConsumeMagic(nil, uri)
	res.AssertFound()

	return s.SessionCookie(res.Cookies())
}

// ConsumeMagic uses a magic link the way the confirm page does: a POST to
// the link (opening it with GET only shows the confirm page).
func (s *FeatureSuite) ConsumeMagic(cookie *nethttp.Cookie, uri string) testinghttp.Response {
	request := s.Http(s.T())
	if cookie != nil {
		request = request.WithCookie(cookie)
	}
	res, err := request.Post(uri, nil)
	s.Require().Nil(err)

	return res
}

// SessionCookie picks the session cookie out of a response's cookies.
func (s *FeatureSuite) SessionCookie(cookies []*nethttp.Cookie) *nethttp.Cookie {
	name := facades.Config().GetString("session.cookie")
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	s.FailNow("session cookie missing")

	return nil
}

// Get requests uri, signed in with cookie (nil = as a guest).
func (s *FeatureSuite) Get(cookie *nethttp.Cookie, uri string) testinghttp.Response {
	request := s.Http(s.T())
	if cookie != nil {
		request = request.WithCookie(cookie)
	}
	res, err := request.Get(uri)
	s.Require().Nil(err)

	return res
}

// Content is a response body.
func (s *FeatureSuite) Content(res testinghttp.Response) string {
	body, err := res.Content()
	s.Nil(err)

	return body
}

// PostForm posts a urlencoded form (cookie nil = as a guest).
func (s *FeatureSuite) PostForm(cookie *nethttp.Cookie, uri, form string) testinghttp.Response {
	return s.form(cookie, "POST", uri, form)
}

// PatchForm patches with a urlencoded form.
func (s *FeatureSuite) PatchForm(cookie *nethttp.Cookie, uri, form string) testinghttp.Response {
	return s.form(cookie, "PATCH", uri, form)
}

func (s *FeatureSuite) form(cookie *nethttp.Cookie, method, uri, form string) testinghttp.Response {
	request := s.Http(s.T()).WithHeader("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		request = request.WithCookie(cookie)
	}
	var res testinghttp.Response
	var err error
	if method == "PATCH" {
		res, err = request.Patch(uri, strings.NewReader(form))
	} else {
		res, err = request.Post(uri, strings.NewReader(form))
	}
	s.Require().Nil(err)

	return res
}

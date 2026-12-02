package unit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"

	"goravel/app/services"
)

type LogFileServiceTestSuite struct {
	suite.Suite
	logs    *services.LogFileService
	created []string
}

func TestLogFileServiceTestSuite(t *testing.T) {
	suite.Run(t, new(LogFileServiceTestSuite))
}

func (s *LogFileServiceTestSuite) SetupTest() {
	s.logs = services.NewLogFileService()
	s.created = nil
}

func (s *LogFileServiceTestSuite) TearDownTest() {
	for _, name := range s.created {
		_ = os.Remove(filepath.Join(services.LogDir, name))
	}
	_ = os.Remove(services.LogDir)
}

func (s *LogFileServiceTestSuite) write(name, content string) {
	// go test runs with the package dir as cwd; the service path is relative.
	s.Nil(os.MkdirAll(services.LogDir, 0o755))
	s.Nil(os.WriteFile(filepath.Join(services.LogDir, name), []byte(content), 0o644))
	s.created = append(s.created, name)
}

func (s *LogFileServiceTestSuite) TestWhitelistAcceptsPlainLogNames() {
	for _, name := range []string{"goravel.log", "goravel-2026-11-08.log", "a_b-c.d.log"} {
		s.True(services.ValidLogName(name), name)
	}
}

func (s *LogFileServiceTestSuite) TestWhitelistRejectsTraversalAndOtherNames() {
	for _, name := range []string{
		"../goravel.log",
		"..",
		"a/b.log",
		"/etc/passwd",
		".env",
		".env.log.bak",
		"goravel.txt",
		"goravel.log/../../x",
		"",
		"space name.log",
	} {
		s.False(services.ValidLogName(name), name)
	}
}

func (s *LogFileServiceTestSuite) TestResolveRejectsInvalidNames() {
	for _, name := range []string{"../goravel.log", "/etc/passwd", ".env"} {
		_, err := s.logs.Path(name)
		s.ErrorIs(err, services.ErrLogFileNotFound, name)
	}
}

func (s *LogFileServiceTestSuite) TestListShowsOnlyWhitelistedFiles() {
	s.write("m8-test.log", "line\n")

	files, err := s.logs.List()
	s.Nil(err)

	found := false
	for _, file := range files {
		s.True(services.ValidLogName(file.Name))
		if file.Name == "m8-test.log" {
			found = true
			s.Equal(int64(5), file.Size)
			s.NotEmpty(file.Modified)
		}
	}
	s.True(found)
}

func (s *LogFileServiceTestSuite) TestTailCapsAt512KB() {
	// A 600 KB file: the tail must skip the first 88 KB.
	s.write("m8-big.log", strings.Repeat("a", 600*1024))

	content, err := s.logs.Tail("m8-big.log")
	s.Nil(err)
	s.Equal(512*1024, len(content))
}

func (s *LogFileServiceTestSuite) TestSearchReturnsLineNumbers() {
	s.write("m8-search.log", "alpha\nbeta needle\ngamma\nneedle again\n")

	matches, err := s.logs.Search("m8-search.log", "needle")
	s.Nil(err)
	s.Equal([]string{"2: beta needle", "4: needle again"}, matches)
}

func (s *LogFileServiceTestSuite) TestDeleteRemovesTheFile() {
	s.write("m8-gone.log", "bye\n")

	s.Nil(s.logs.Delete("m8-gone.log"))
	_, err := os.Stat(filepath.Join(services.LogDir, "m8-gone.log"))
	s.True(os.IsNotExist(err))

	s.ErrorIs(s.logs.Delete("../goravel.log"), services.ErrLogFileNotFound)
}

// The logger trims trailing zeros from the milliseconds; the viewer pads
// them so the time column lines up.
func (s *LogFileServiceTestSuite) TestEntryTimesHaveThreeDigitMillis() {
	s.write("m9-stamps.log", "[2026-12-02 09:13:26.03] local.info: a\n[2026-12-02 09:13:26.034] local.info: b\n[2026-12-02 09:13:27] local.info: c\n")
	page, err := s.logs.Entries("m9-stamps.log", services.LogPageQuery{Page: 1, PerPage: 10})
	s.Require().Nil(err)
	times := []string{}
	for _, entry := range page.Entries {
		times = append(times, entry.Time)
	}
	s.ElementsMatch([]string{"2026-12-02 09:13:26.030", "2026-12-02 09:13:26.034", "2026-12-02 09:13:27"}, times)
}

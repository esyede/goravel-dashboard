package unit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/goravel/framework/support"
	"github.com/stretchr/testify/suite"

	"goravel/tests"
)

type I18nParityTestSuite struct {
	suite.Suite
	tests.TestCase
}

func TestI18nParityTestSuite(t *testing.T) {
	suite.Run(t, new(I18nParityTestSuite))
}

// Every client string exists in both locales with identical key sets (DoD 4).
func (s *I18nParityTestSuite) TestClientLocalesHaveIdenticalKeys() {
	en := s.loadJSON("resources/js/lib/i18n/en.json")
	id := s.loadJSON("resources/js/lib/i18n/id.json")

	s.Equal(flatten(en), flatten(id))
}

// Server strings mirror the same way (DoD 4).
func (s *I18nParityTestSuite) TestServerLocalesHaveIdenticalKeys() {
	entries, err := os.ReadDir(filepath.Join(support.RelativePath, "lang", "en"))
	s.Nil(err)

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		en := s.loadJSON(filepath.Join("lang", "en", entry.Name()))
		id := s.loadJSON(filepath.Join("lang", "id", entry.Name()))
		s.Equal(flatten(en), flatten(id), entry.Name())
	}
}

// Every $t("…") key used in a Svelte page resolves in the client catalogue.
func (s *I18nParityTestSuite) TestEveryUsedKeyExists() {
	en := s.loadJSON("resources/js/lib/i18n/en.json")
	flat := flatten(en)

	pattern := regexp.MustCompile(`\$t\(\s*"([a-z0-9_.]+)"`)
	used := map[string]bool{}

	err := filepath.Walk(filepath.Join(support.RelativePath, "resources", "js"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".svelte") {
			return err
		}

		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}

		for _, match := range pattern.FindAllStringSubmatch(string(raw), -1) {
			used[match[1]] = true
		}

		return nil
	})
	s.Nil(err)
	s.NotEmpty(used)

	for key := range used {
		s.Contains(flat, key)
	}
}

func (s *I18nParityTestSuite) loadJSON(path string) map[string]any {
	raw, err := os.ReadFile(filepath.Join(support.RelativePath, path))
	s.Nil(err)

	var payload map[string]any
	s.Nil(json.Unmarshal(raw, &payload))

	return payload
}

// flatten renders every leaf path so nested key sets compare exactly.
func flatten(payload map[string]any) map[string]string {
	flat := map[string]string{}

	var walk func(prefix string, value any)
	walk = func(prefix string, value any) {
		if children, ok := value.(map[string]any); ok {
			for key, child := range children {
				walk(prefix+"."+key, child)
			}

			return
		}

		flat[prefix] = ""
	}

	for key, value := range payload {
		walk(key, value)
	}

	return flat
}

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

// Every literal key the views and controllers translate exists in lang/en
// (file.key…); keys built at runtime ("ui.roles." + role) are not checked.
func (s *I18nParityTestSuite) TestEveryUsedKeyExists() {
	known := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(support.RelativePath, "lang", "en"))
	s.Nil(err)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		prefix := strings.TrimSuffix(entry.Name(), ".json")
		for key := range flatten(s.loadJSON(filepath.Join("lang", "en", entry.Name()))) {
			known[prefix+"."+key] = true
		}
	}

	pattern := regexp.MustCompile(`\b(?:p\.T|p\.Tf|p\.Count|Lang\(ctx\)\.Get|Flash(?:Success|Error))\("([a-z_]+(?:\.[a-z_]*[a-z])+)"`)
	used := map[string]string{}
	for _, dir := range []string{"app/views", "app/http/controllers", "app/http/controllers/admin"} {
		files, err := filepath.Glob(filepath.Join(support.RelativePath, dir, "*"))
		s.Nil(err)
		for _, file := range files {
			if strings.HasSuffix(file, "_templ.go") || !(strings.HasSuffix(file, ".templ") || strings.HasSuffix(file, ".go")) {
				continue
			}
			raw, err := os.ReadFile(file)
			s.Nil(err)
			for _, match := range pattern.FindAllStringSubmatch(string(raw), -1) {
				used[match[1]] = filepath.Base(file)
			}
		}
	}
	s.NotEmpty(used)
	for key, file := range used {
		s.True(known[key], "%s: missing lang key %s", file, key)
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

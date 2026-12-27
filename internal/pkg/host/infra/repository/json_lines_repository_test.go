package repository

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"
)

func TestJSONLinesRepositoryTestSuite(t *testing.T) {
	suite.Run(t, new(JSONLinesRepositoryTestSuite))
}

type JSONLinesRepositoryTestSuite struct {
	suite.Suite

	filePath   string
	repository *JSONLinesRepository[jsonLinesEntry]
}

type jsonLinesEntry struct {
	Name string `json:"name"`
}

func (t *JSONLinesRepositoryTestSuite) SetupTest() {
	t.filePath = filepath.Join(t.T().TempDir(), "entries.jsonl")
	t.repository = NewJSONLinesRepository[jsonLinesEntry]()
}

func (t *JSONLinesRepositoryTestSuite) writeFile(content string) {
	t.Require().NoError(os.WriteFile(t.filePath, []byte(content), 0600))
}

func (t *JSONLinesRepositoryTestSuite) TestLoad_ReturnsEntriesInAppendedOrder() {
	expected := []jsonLinesEntry{{Name: "c"}, {Name: "a"}, {Name: "b"}}

	for _, entry := range expected {
		t.Require().NoError(t.repository.Append(t.filePath, entry))
	}

	entries, err := t.repository.Load(t.filePath)

	t.NoError(err)
	t.Equal(expected, entries)
}

func (t *JSONLinesRepositoryTestSuite) TestAppend_WritesEntryBeforeReturning() {
	t.Require().NoError(t.repository.Append(t.filePath, jsonLinesEntry{Name: "a"}))

	content, err := os.ReadFile(t.filePath)
	t.Require().NoError(err)
	t.Equal("{\"name\":\"a\"}\n", string(content))

	t.Require().NoError(t.repository.Append(t.filePath, jsonLinesEntry{Name: "b"}))

	content, err = os.ReadFile(t.filePath)
	t.Require().NoError(err)
	t.Equal("{\"name\":\"a\"}\n{\"name\":\"b\"}\n", string(content))
}

func (t *JSONLinesRepositoryTestSuite) TestAppend_KeepsEntryOnOneLine() {
	entry := jsonLinesEntry{Name: "first\nsecond"}
	t.Require().NoError(t.repository.Append(t.filePath, entry))

	content, err := os.ReadFile(t.filePath)
	t.Require().NoError(err)
	t.Equal(1, strings.Count(string(content), "\n"))

	entries, err := t.repository.Load(t.filePath)

	t.NoError(err)
	t.Equal([]jsonLinesEntry{entry}, entries)
}

func (t *JSONLinesRepositoryTestSuite) TestAppend_CreatesParentDirectory() {
	filePath := filepath.Join(t.T().TempDir(), "missing", "directory", "entries.jsonl")

	t.Require().NoError(t.repository.Append(filePath, jsonLinesEntry{Name: "a"}))
	t.FileExists(filePath)
}

func (t *JSONLinesRepositoryTestSuite) TestLoad_MissingFile() {
	entries, err := t.repository.Load(t.filePath)

	t.NoError(err)
	t.Empty(entries)
}

func (t *JSONLinesRepositoryTestSuite) TestLoad_SkipsLastLineCutShort() {
	t.writeFile("{\"name\":\"a\"}\n{\"name\":\"b\"}\n{\"name\":\"c")

	entries, err := t.repository.Load(t.filePath)

	t.NoError(err)
	t.Equal([]jsonLinesEntry{{Name: "a"}, {Name: "b"}}, entries)
}

func (t *JSONLinesRepositoryTestSuite) TestLoad_SkipsUndecodableLine() {
	t.writeFile("{\"name\":\"a\"}\nnot json\n{\"name\":\"b\"}\n")

	entries, err := t.repository.Load(t.filePath)

	t.NoError(err)
	t.Equal([]jsonLinesEntry{{Name: "a"}, {Name: "b"}}, entries)
}

func (t *JSONLinesRepositoryTestSuite) TestLoad_LongLine() {
	expected := []jsonLinesEntry{{Name: strings.Repeat("a", 128*1024)}, {Name: "b"}}

	for _, entry := range expected {
		t.Require().NoError(t.repository.Append(t.filePath, entry))
	}

	entries, err := t.repository.Load(t.filePath)

	t.NoError(err)
	t.Equal(expected, entries)
}

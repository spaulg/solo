package repository

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/suite"
)

func TestAppendFileStoreTestSuite(t *testing.T) {
	suite.Run(t, new(AppendFileStoreTestSuite))
}

type AppendFileStoreTestSuite struct {
	suite.Suite
}

func (t *AppendFileStoreTestSuite) TestAppend_CreatesParentDirectory() {
	filePath := filepath.Join(t.T().TempDir(), "missing", "directory", "step.out")

	t.Require().NoError(NewAppendFileStore().Append(filePath, []byte("output")))

	content, err := os.ReadFile(filePath)
	t.Require().NoError(err)
	t.Equal("output", string(content))
}

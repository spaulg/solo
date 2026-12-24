package terminal

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/suite"
)

func TestLogOutputTestSuite(t *testing.T) {
	suite.Run(t, new(LogOutputTestSuite))
}

type LogOutputTestSuite struct {
	suite.Suite

	logger *logrus.Logger
	output *bytes.Buffer
}

func (t *LogOutputTestSuite) SetupTest() {
	t.output = &bytes.Buffer{}
	t.logger = logrus.New()
	t.logger.SetOutput(t.output)
}

func (t *LogOutputTestSuite) TestHoldOutput() {
	release := holdOutput(t.logger)

	t.logger.Warn("first")
	t.logger.Warn("second")
	t.Empty(t.output.String())

	release()
	t.Contains(t.output.String(), "first")
	t.Less(strings.Index(t.output.String(), "first"), strings.Index(t.output.String(), "second"))

	// Later output is written directly
	t.logger.Warn("third")
	t.Contains(t.output.String(), "third")
}

func (t *LogOutputTestSuite) TestHoldLogOutput_RestoresStandardLogger() {
	original := logrus.StandardLogger().Out

	release := HoldLogOutput()
	t.NotSame(original, logrus.StandardLogger().Out)

	release()
	t.Same(original, logrus.StandardLogger().Out)
}

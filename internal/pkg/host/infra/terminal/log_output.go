package terminal

import (
	"bytes"
	"io"

	"github.com/sirupsen/logrus"
)

// HoldLogOutput holds back what is logged through logrus, by the compose library
// and project loading, so that it does not corrupt a full-screen display. The
// returned function writes what was held to the original output, and restores it.
//
// Do not use logrus elsewhere. Solo logs through slog.
func HoldLogOutput() (release func()) {
	return holdOutput(logrus.StandardLogger())
}

func holdOutput(logger *logrus.Logger) func() {
	var held bytes.Buffer

	original := logger.Out
	logger.SetOutput(&held)

	return func() {
		// Nothing writes to the buffer once the output is restored
		logger.SetOutput(original)
		_, _ = io.Copy(original, &held)
	}
}

package progress

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/spaulg/solo/internal/pkg/host/domain"
	"github.com/spaulg/solo/internal/pkg/host/domain/events"
)

type ProgressEventPublisher struct {
	logger       *slog.Logger
	config       *domain.Config
	project      domain.Project
	eventManager events.Manager
	projectName  string
	stream       io.ReadCloser
	clock        func() time.Time
}

func NewProgressEventPublisher(
	logger *slog.Logger,
	config *domain.Config,
	project domain.Project,
	eventManager events.Manager,
	projectName string,
	stream io.ReadCloser,
	clock func() time.Time,
) *ProgressEventPublisher {
	return &ProgressEventPublisher{
		logger:       logger,
		config:       config,
		project:      project,
		eventManager: eventManager,
		projectName:  projectName,
		stream:       stream,
		clock:        clock,
	}
}

// PublishStreamedProgressEvents publishes the messages in the stream until it ends. Lines
// can have any length, because an error can include the output of a build.
func (t *ProgressEventPublisher) PublishStreamedProgressEvents() {
	reader := bufio.NewReader(t.stream)

	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			t.publishLine(line)
		}

		if err != nil {
			if !errors.Is(err, io.EOF) {
				t.logger.Error("Error reading progress stream", slog.Any("error", err))
			}

			return
		}
	}
}

func (t *ProgressEventPublisher) publishLine(line []byte) {
	composeProgress := ComposeProgress{}
	if err := json.Unmarshal(line, &composeProgress); err != nil {
		t.logger.Error("Error unmarshaling JSON", slog.String("line", string(line)), slog.Any("error", err))
		return
	}

	if composeProgress.Error {
		t.eventManager.Publish(&OrchestratorFailedEvent{
			OccurredAt: t.clock(),
			Message:    strings.TrimSpace(composeProgress.Message),
		})

		return
	}

	if event := composeProgress.ToEvent(t.projectName); event != nil {
		event.OccurredAt = t.clock()
		t.eventManager.Publish(event)
	}
}

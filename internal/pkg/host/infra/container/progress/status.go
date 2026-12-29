package progress

import (
	"crypto/md5"
	"encoding/hex"
	"strings"

	progress2 "github.com/spaulg/solo/internal/pkg/common/domain/container/progress"
)

// ComposeProgress is a message about progress from Docker Compose. It is about either a
// resource or, if Error is set, the whole command.
type ComposeProgress struct {
	ID       string `json:"id"`
	ParentID string `json:"parent_id"`
	Status   string `json:"status"`
	Text     string `json:"text"`
	Error    bool   `json:"error"`
	Message  string `json:"message"`
}

// ToEvent returns nil for a message that is not about an action on a resource. The action
// is unknown if Docker reports how it ended without naming it.
func (t *ComposeProgress) ToEvent(projectName string) *ComposeProgressEvent {
	// Messages with a parent are about part of a resource, such as a layer of an image
	if t.ParentID != "" {
		return nil
	}

	entityType, fullEntityName, found := strings.Cut(t.ID, " ")
	if !found {
		return nil
	}

	entityTypeEnum := progress2.EntityTypeNameFromString(entityType)
	if entityTypeEnum == progress2.UnknownEntityType {
		return nil
	}

	action, status := t.convertActionStatus()
	if status == progress2.UnknownProgress {
		return nil
	}

	fullEntityName = strings.Trim(strings.TrimSpace(fullEntityName), "\"")
	projectEntityName := trimProjectName(fullEntityName, projectName)

	if len(projectEntityName) == 0 {
		return nil
	}

	// Context id to represent the target across multiple event
	hash := md5.Sum([]byte(action.String() + ":" + entityType + ":" + projectEntityName)) // nolint:gosec
	contextID := hex.EncodeToString(hash[:])

	return &ComposeProgressEvent{
		ContextID:         contextID,         // MD5 of the status, type and entity name triple
		Action:            action,            // Start, Stop, Create, Remove, Build, Pull
		EntityType:        entityTypeEnum,    // Volume, Network, Container, Image
		FullEntityName:    fullEntityName,    // Full projectEntityName name in docker being actioned
		ProjectEntityName: projectEntityName, // Project projectEntityName name in compose being actioned
		Status:            status,            // InProgress, Complete or Failed
	}
}

// trimProjectName removes the project name only if a separator follows it, because the
// name of another resource can begin with the same letters.
func trimProjectName(name string, projectName string) string {
	for _, separator := range []string{"-", "_"} {
		if trimmed, found := strings.CutPrefix(name, projectName+separator); found {
			return trimmed
		}
	}

	return name
}

func (t *ComposeProgress) convertActionStatus() (progress2.ComposeProgressAction, progress2.ComposeProgressStatus) {
	var actions map[string]progress2.ComposeProgressAction
	var status progress2.ComposeProgressStatus

	switch t.Status {
	case "Working":
		status = progress2.InProgress
		actions = map[string]progress2.ComposeProgressAction{
			"Building": progress2.Build,
			"Pulling":  progress2.Pull,
			"Creating": progress2.Create,
			"Recreate": progress2.Create,
			"Starting": progress2.Start,
			"Stopping": progress2.Stop,
			"Removing": progress2.Remove,
		}

	case "Done":
		status = progress2.Complete
		actions = map[string]progress2.ComposeProgressAction{
			"Built":     progress2.Build,
			"Pulled":    progress2.Pull,
			"Created":   progress2.Create,
			"Recreated": progress2.Create,
			"Started":   progress2.Start,
			"Stopped":   progress2.Stop,
			"Removed":   progress2.Remove,
		}

	// The text of these is a message, and not the action
	case "Warning":
		return progress2.Unknown, progress2.Complete
	case "Error":
		return progress2.Unknown, progress2.Failed
	}

	action, ok := actions[t.Text]
	if !ok {
		return progress2.Unknown, progress2.UnknownProgress
	}

	return action, status
}

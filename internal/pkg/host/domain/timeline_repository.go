package domain

type TimelineRepository interface {
	Append(filePath string, entry TimelineEntry) error
	Load(filePath string) ([]TimelineEntry, error)
}

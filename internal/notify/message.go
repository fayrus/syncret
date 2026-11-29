package notify

import (
	"fmt"
	"strings"
	"time"
)

type Payload struct {
	InstanceName string
	EventName    string
	AccountID    string
	Region       string
	SourceSecret string
	EventSecret  string
	TargetSecret string
	ECSCluster   string
	ECSServices  []string
	RequestID    string
	Actions      []string
	Status       Status
	ErrorMessage string
	OccurredAt   time.Time
	TimezoneName string
}

type Status string

const (
	StatusSuccess Status = "✅ Success"
	StatusFailed  Status = "❌ Failed"
	StatusSkipped Status = "⚠️ Skipped"
)

// color is the accent used for the status in every channel.
func (s Status) color() string {
	switch s {
	case StatusFailed:
		return "#E01E5A"
	case StatusSkipped:
		return "#ECB22E"
	default:
		return "#2EB67D"
	}
}

// field is a labeled value shown in the body of a notification.
type field struct {
	label string
	value string
}

func (p Payload) status() Status {
	if p.Status == "" {
		return StatusSuccess
	}
	return p.Status
}

func (p Payload) title() string {
	if p.InstanceName == "" {
		return "Syncret"
	}
	return "Syncret — " + p.InstanceName
}

// summary is the one-line outcome, for example "✅ Success · RotationSucceeded".
func (p Payload) summary() string {
	if p.EventName == "" {
		return string(p.status())
	}
	return string(p.status()) + " · " + p.EventName
}

// fallback is the plain text shown where the layout cannot be, such as push notifications.
func (p Payload) fallback() string {
	return p.title() + ": " + p.summary()
}

// details returns the resource fields in display order, omitting empty ones.
func (p Payload) details() []field {
	all := []field{
		{"Account", p.AccountID},
		{"Region", p.Region},
		{"Source secret", p.SourceSecret},
		{"Event secret", p.EventSecret},
		{"Target secret", p.TargetSecret},
		{"ECS cluster", p.ECSCluster},
		{"ECS services", strings.Join(p.ECSServices, ", ")},
	}
	var out []field
	for _, f := range all {
		if f.value != "" {
			out = append(out, f)
		}
	}
	return out
}

// occurredAt formats the invocation time in the configured timezone, falling back to UTC.
func (p Payload) occurredAt() string {
	name := p.TimezoneName
	if name == "" {
		name = "UTC"
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		name = "UTC"
		location = time.UTC
	}
	return fmt.Sprintf("%s (%s)", p.OccurredAt.In(location).Format("2006-01-02 15:04:05 -07:00"), name)
}

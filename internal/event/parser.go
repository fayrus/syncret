package event

import (
	"encoding/json"
	"fmt"
	"slices"
)

type EventName string

const (
	RotationSucceeded EventName = "RotationSucceeded"
	PutSecretValue    EventName = "PutSecretValue"
	RotationFailed    EventName = "RotationFailed"
)

type Event struct {
	Name EventName
	// SecretARN is the secret as recorded in the event: always the full ARN for rotation events, but for
	// PutSecretValue whatever the caller sent (name, partial ARN, or full ARN).
	SecretARN string
	// VersionStages are the staging labels requested by PutSecretValue; empty means AWSCURRENT.
	VersionStages []string
}

func (e *Event) ShouldRedeploy() bool {
	return e.Name == RotationSucceeded || e.Name == PutSecretValue
}

// SetsCurrentValue reports whether the event leaves a new current value. A PutSecretValue with staging
// labels that exclude AWSCURRENT, such as the AWSPENDING version a rotation writes before it finishes,
// does not.
func (e *Event) SetsCurrentValue() bool {
	return e.Name != PutSecretValue || len(e.VersionStages) == 0 || slices.Contains(e.VersionStages, "AWSCURRENT")
}

type rawEvent struct {
	Source     string `json:"source"`
	DetailType string `json:"detail-type"`
	Detail     struct {
		EventSource       string `json:"eventSource"`
		EventName         string `json:"eventName"`
		RequestParameters struct {
			SecretID      string   `json:"secretId"`
			VersionStages []string `json:"versionStages"`
		} `json:"requestParameters"`
		AdditionalEventData struct {
			SecretID string `json:"SecretId"`
		} `json:"additionalEventData"`
	} `json:"detail"`
}

func Parse(data []byte) (*Event, error) {
	var raw rawEvent
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("event: parse: %w", err)
	}

	if raw.Source != "aws.secretsmanager" {
		return nil, fmt.Errorf("event: unexpected source %q", raw.Source)
	}

	if raw.Detail.EventSource != "secretsmanager.amazonaws.com" {
		return nil, fmt.Errorf("event: unexpected eventSource %q", raw.Detail.EventSource)
	}

	name := EventName(raw.Detail.EventName)
	switch name {
	case RotationSucceeded, PutSecretValue, RotationFailed:
	default:
		return nil, fmt.Errorf("event: unknown eventName %q", name)
	}

	var secretARN string
	switch name {
	case PutSecretValue:
		secretARN = raw.Detail.RequestParameters.SecretID
	default:
		secretARN = raw.Detail.AdditionalEventData.SecretID
	}

	if secretARN == "" {
		return nil, fmt.Errorf("event: missing secret ARN for %q", name)
	}

	evt := &Event{Name: name, SecretARN: secretARN}
	if name == PutSecretValue {
		evt.VersionStages = raw.Detail.RequestParameters.VersionStages
	}
	return evt, nil
}

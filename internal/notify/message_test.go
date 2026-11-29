package notify

import (
	"testing"
	"time"
)

var testTime = time.Date(2026, 6, 20, 18, 6, 17, 0, time.UTC)

// fullPayload has every field set, as for a successful run with both actions.
func fullPayload() Payload {
	return Payload{
		InstanceName: "V4 Production",
		EventName:    "RotationSucceeded",
		AccountID:    "123456789012",
		Region:       "us-east-1",
		SourceSecret: "example-source",
		TargetSecret: "example-target",
		ECSCluster:   "my-cluster",
		ECSServices:  []string{"backend", "worker"},
		RequestID:    "request-123",
		Actions: []string{
			"✅ Target secret updated",
			"✅ ECS force-deployment request accepted",
		},
		Status:       StatusSuccess,
		OccurredAt:   testTime,
		TimezoneName: "America/Lima",
	}
}

func TestPayload_summary(t *testing.T) {
	tests := []struct {
		name         string
		payload      Payload
		wantTitle    string
		wantSummary  string
		wantFallback string
	}{
		{
			name:         "instance name and event",
			payload:      fullPayload(),
			wantTitle:    "Syncret — V4 Production",
			wantSummary:  "✅ Success · RotationSucceeded",
			wantFallback: "Syncret — V4 Production: ✅ Success · RotationSucceeded",
		},
		{
			name:         "no instance name, empty status defaults to success",
			payload:      Payload{EventName: "PutSecretValue"},
			wantTitle:    "Syncret",
			wantSummary:  "✅ Success · PutSecretValue",
			wantFallback: "Syncret: ✅ Success · PutSecretValue",
		},
		{
			name:         "no event name",
			payload:      Payload{Status: StatusFailed},
			wantTitle:    "Syncret",
			wantSummary:  "❌ Failed",
			wantFallback: "Syncret: ❌ Failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.payload.title(); got != tt.wantTitle {
				t.Errorf("title() = %q, want %q", got, tt.wantTitle)
			}
			if got := tt.payload.summary(); got != tt.wantSummary {
				t.Errorf("summary() = %q, want %q", got, tt.wantSummary)
			}
			if got := tt.payload.fallback(); got != tt.wantFallback {
				t.Errorf("fallback() = %q, want %q", got, tt.wantFallback)
			}
		})
	}
}

func TestStatus_color(t *testing.T) {
	for status, want := range map[Status]string{
		StatusSuccess: "#2EB67D",
		StatusFailed:  "#E01E5A",
		StatusSkipped: "#ECB22E",
	} {
		if got := status.color(); got != want {
			t.Errorf("%q.color() = %q, want %q", status, got, want)
		}
	}
}

func TestPayload_details(t *testing.T) {
	t.Run("all fields in display order", func(t *testing.T) {
		p := fullPayload()
		p.EventSecret = "unexpected-source"
		want := []field{
			{"Account", "123456789012"},
			{"Region", "us-east-1"},
			{"Source secret", "example-source"},
			{"Event secret", "unexpected-source"},
			{"Target secret", "example-target"},
			{"ECS cluster", "my-cluster"},
			{"ECS services", "backend, worker"},
		}
		assertFields(t, p.details(), want)
	})

	t.Run("empty fields are omitted", func(t *testing.T) {
		p := Payload{SourceSecret: "example-source", Region: "us-east-1"}
		assertFields(t, p.details(), []field{{"Region", "us-east-1"}, {"Source secret", "example-source"}})
	})
}

func assertFields(t *testing.T, got, want []field) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("details() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("details()[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestPayload_occurredAt(t *testing.T) {
	tests := []struct {
		timezone string
		want     string
	}{
		{"America/Lima", "2026-06-20 13:06:17 -05:00 (America/Lima)"},
		{"America/New_York", "2026-06-20 14:06:17 -04:00 (America/New_York)"},
		{"", "2026-06-20 18:06:17 +00:00 (UTC)"},
		{"Not/AZone", "2026-06-20 18:06:17 +00:00 (UTC)"},
	}
	for _, tt := range tests {
		p := Payload{OccurredAt: testTime, TimezoneName: tt.timezone}
		if got := p.occurredAt(); got != tt.want {
			t.Errorf("occurredAt() with %q = %q, want %q", tt.timezone, got, tt.want)
		}
	}
}

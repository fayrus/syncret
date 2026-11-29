package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// captureServer records the JSON body of the last request into v.
func captureServer(t *testing.T, v any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", ct)
		}
		if err := json.NewDecoder(r.Body).Decode(v); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSlack_Send(t *testing.T) {
	t.Run("posts the message", func(t *testing.T) {
		var got slackMessage
		srv := captureServer(t, &got)

		if err := NewSlack(srv.URL).Send(context.Background(), fullPayload()); err != nil {
			t.Fatalf("Send() unexpected error: %v", err)
		}
		if got.Text != "Syncret — V4 Production: ✅ Success · RotationSucceeded" {
			t.Errorf("text = %q, want the fallback summary", got.Text)
		}
	})

	t.Run("non-2xx response returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("no_service"))
		}))
		defer srv.Close()

		err := NewSlack(srv.URL).Send(context.Background(), Payload{OccurredAt: testTime})
		if err == nil || !strings.HasPrefix(err.Error(), "notify: slack: ") {
			t.Fatalf("Send() error = %v, want a notify: slack: error", err)
		}
	})
}

func TestSlackMessageFor_success(t *testing.T) {
	msg := slackMessageFor(fullPayload())

	if len(msg.Blocks) != 1 || msg.Blocks[0].Type != "header" || msg.Blocks[0].Text.Text != "Syncret — V4 Production" {
		t.Errorf("blocks = %+v, want a single header block with the title", msg.Blocks)
	}
	if len(msg.Attachments) != 1 || msg.Attachments[0].Color != "#2EB67D" {
		t.Fatalf("attachments = %+v, want one green attachment", msg.Attachments)
	}
	want := []string{
		"section: *✅ Success · RotationSucceeded*",
		"fields: *Account*\n123456789012 | *Region*\nus-east-1 | *Source secret*\nexample-source | *Target secret*\nexample-target | *ECS cluster*\nmy-cluster | *ECS services*\nbackend, worker",
		"section: *Actions*\n✅ Target secret updated\n✅ ECS force-deployment request accepted",
		"context: 2026-06-20 13:06:17 -05:00 (America/Lima)\nRequest ID request-123",
	}
	assertSlackBody(t, msg.Attachments[0].Blocks, want)
}

// assertSlackBody compares blocks rendered as "type: text" lines.
func assertSlackBody(t *testing.T, blocks []slackBlock, want []string) {
	t.Helper()
	got := make([]string, len(blocks))
	for i, b := range blocks {
		got[i] = describeSlackBlock(b)
	}
	if strings.Join(got, "\n---\n") != strings.Join(want, "\n---\n") {
		t.Errorf("body =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func describeSlackBlock(b slackBlock) string {
	var texts []string
	for _, f := range append(b.Fields, b.Elements...) {
		texts = append(texts, f.Text)
	}
	switch {
	case b.Text != nil:
		return b.Type + ": " + b.Text.Text
	case len(b.Fields) > 0:
		return "fields: " + strings.Join(texts, " | ")
	default:
		return b.Type + ": " + strings.Join(texts, " | ")
	}
}

func TestSlackMessageFor_failure(t *testing.T) {
	msg := slackMessageFor(Payload{
		EventName:    "PutSecretValue",
		SourceSecret: "configured-source",
		Actions:      []string{"❌ Event rejected by source secret guard"},
		Status:       StatusFailed,
		ErrorMessage: "Event secret does not match the configured source secret",
		OccurredAt:   testTime,
	})

	if got := msg.Attachments[0].Color; got != "#E01E5A" {
		t.Errorf("color = %q, want red", got)
	}
	body := msg.Attachments[0].Blocks
	if got := body[3].Text.Text; got != "*Error*\nEvent secret does not match the configured source secret" {
		t.Errorf("error block = %q", got)
	}
	if footer := body[len(body)-1].Elements[0].Text; strings.Contains(footer, "Request ID") {
		t.Errorf("footer = %q, want no request ID when it is empty", footer)
	}
}

func TestSlackMessageFor_minimal(t *testing.T) {
	msg := slackMessageFor(Payload{EventName: "RotationFailed", Status: StatusSkipped, OccurredAt: testTime})

	if got := msg.Attachments[0].Color; got != "#ECB22E" {
		t.Errorf("color = %q, want amber", got)
	}
	body := msg.Attachments[0].Blocks
	if len(body) != 2 || body[0].Type != "section" || body[1].Type != "context" {
		t.Errorf("body = %+v, want only the summary and the footer", body)
	}
}

func TestSlackMessageFor_escapesText(t *testing.T) {
	msg := slackMessageFor(Payload{
		InstanceName: "Prod <EU> & Co",
		EventName:    "RotationSucceeded",
		SourceSecret: "a<b>&c",
		OccurredAt:   testTime,
	})

	if got := msg.Blocks[0].Text.Text; got != "Syncret — Prod <EU> & Co" {
		t.Errorf("header = %q, want the plain_text title unescaped", got)
	}
	if !strings.Contains(msg.Text, "Prod &lt;EU&gt; &amp; Co") {
		t.Errorf("text = %q, want escaped instance name", msg.Text)
	}
	if got := msg.Attachments[0].Blocks[1].Fields[0].Text; got != "*Source secret*\na&lt;b&gt;&amp;c" {
		t.Errorf("field = %q, want escaped value", got)
	}
}

func TestSlackMessageFor_truncatesLongFields(t *testing.T) {
	services := make([]string, 300)
	for i := range services {
		services[i] = "service-&-name"
	}
	msg := slackMessageFor(Payload{ECSCluster: "c", ECSServices: services, OccurredAt: testTime})

	got := msg.Attachments[0].Blocks[1].Fields[1].Text
	if n := utf8.RuneCountInString(got); n > slackFieldMax {
		t.Errorf("field length = %d, want at most %d", n, slackFieldMax)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("field = …%q, want an ellipsis", got[len(got)-20:])
	}
}

func TestTruncateEscaped(t *testing.T) {
	tests := []struct {
		in   string
		max  int
		want string
	}{
		{"short", 10, "short"},
		{"abcdefghij", 5, "abcd…"},
		{"ab&amp;cd", 6, "ab…"},
		{"a&lt;b&amp;", 8, "a&lt;b…"},
	}
	for _, tt := range tests {
		if got := truncateEscaped(tt.in, tt.max); got != tt.want {
			t.Errorf("truncateEscaped(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
		}
	}
}

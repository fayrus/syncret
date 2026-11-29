package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGoogleChat_Send(t *testing.T) {
	t.Run("posts the message", func(t *testing.T) {
		var got gchatMessage
		srv := captureServer(t, &got)

		if err := NewGoogleChat(srv.URL).Send(context.Background(), fullPayload()); err != nil {
			t.Fatalf("Send() unexpected error: %v", err)
		}
		if got.FallbackText != "Syncret — V4 Production: ✅ Success · RotationSucceeded" {
			t.Errorf("fallbackText = %q, want the fallback summary", got.FallbackText)
		}
	})

	t.Run("non-2xx response returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		err := NewGoogleChat(srv.URL).Send(context.Background(), Payload{OccurredAt: testTime})
		if err == nil || !strings.HasPrefix(err.Error(), "notify: gchat: ") {
			t.Fatalf("Send() error = %v, want a notify: gchat: error", err)
		}
	})

	t.Run("invalid webhook URL returns error", func(t *testing.T) {
		err := NewGoogleChat("://invalid-url").Send(context.Background(), Payload{OccurredAt: testTime})
		if err == nil {
			t.Fatal("Send() expected error for invalid URL, got nil")
		}
	})
}

func TestGchatMessageFor_success(t *testing.T) {
	msg := gchatMessageFor(fullPayload())

	if len(msg.CardsV2) != 1 || msg.CardsV2[0].CardID != "syncret" {
		t.Fatalf("cardsV2 = %+v, want one card with id syncret", msg.CardsV2)
	}
	card := msg.CardsV2[0].Card
	if card.Header.Title != "Syncret — V4 Production" || card.Header.Subtitle != "RotationSucceeded" {
		t.Errorf("header = %+v, want the title and event", card.Header)
	}
	want := []string{
		`Status=<font color="#2EB67D"><b>✅ Success</b></font>|Account=123456789012|Region=us-east-1|Source secret=example-source|Target secret=example-target|ECS cluster=my-cluster|ECS services=backend, worker`,
		"Actions: ✅ Target secret updated<br>✅ ECS force-deployment request accepted",
		"Date=2026-06-20 13:06:17 -05:00 (America/Lima)|Request ID=request-123",
	}
	assertGchatSections(t, card.Sections, want)
}

func assertGchatSections(t *testing.T, sections []gchatSection, want []string) {
	t.Helper()
	got := make([]string, len(sections))
	for i, s := range sections {
		got[i] = describeGchatSection(s)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("sections =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func describeGchatSection(s gchatSection) string {
	if s.Header != "" {
		return s.Header + ": " + s.Widgets[0].TextParagraph.Text
	}
	return strings.Join(labeledTexts(s), "|")
}

func TestGchatMessageFor_failure(t *testing.T) {
	msg := gchatMessageFor(Payload{
		EventName:    "PutSecretValue",
		EventSecret:  "unexpected-source",
		Status:       StatusFailed,
		ErrorMessage: "Event secret does not match the configured source secret",
		OccurredAt:   testTime,
	})

	card := msg.CardsV2[0].Card
	overview := labeledTexts(card.Sections[0])
	want := []string{
		`Status=<font color="#E01E5A"><b>❌ Failed</b></font>`,
		"Error=Event secret does not match the configured source secret",
		"Event secret=unexpected-source",
	}
	if strings.Join(overview, "|") != strings.Join(want, "|") {
		t.Errorf("overview = %v, want %v", overview, want)
	}
	if len(card.Sections) != 2 {
		t.Errorf("sections = %d, want overview and footer only (no actions)", len(card.Sections))
	}
	if footer := labeledTexts(card.Sections[1]); len(footer) != 1 {
		t.Errorf("footer = %v, want only the date when the request ID is empty", footer)
	}
}

func TestGchatMessageFor_escapesWidgetText(t *testing.T) {
	msg := gchatMessageFor(Payload{
		InstanceName: "Prod <EU> & Co",
		SourceSecret: "a<b>&c",
		Actions:      []string{"✅ <done>"},
		Status:       StatusSkipped,
		OccurredAt:   testTime,
	})

	card := msg.CardsV2[0].Card
	if card.Header.Title != "Syncret — Prod &lt;EU&gt; &amp; Co" || msg.FallbackText != "Syncret — Prod <EU> & Co: ⚠️ Skipped" {
		t.Errorf("title = %q, fallback = %q, want an escaped title and a plain fallback", card.Header.Title, msg.FallbackText)
	}
	overview := labeledTexts(card.Sections[0])
	if overview[0] != `Status=<font color="#ECB22E"><b>⚠️ Skipped</b></font>` {
		t.Errorf("status = %q, want amber", overview[0])
	}
	if overview[1] != "Source secret=a&lt;b&gt;&amp;c" {
		t.Errorf("source = %q, want HTML-escaped value", overview[1])
	}
	if got := card.Sections[1].Widgets[0].TextParagraph.Text; got != "✅ &lt;done&gt;" {
		t.Errorf("actions = %q, want HTML-escaped action", got)
	}
}

func labeledTexts(s gchatSection) []string {
	var out []string
	for _, w := range s.Widgets {
		if w.DecoratedText != nil {
			out = append(out, w.DecoratedText.TopLabel+"="+w.DecoratedText.Text)
		}
	}
	return out
}

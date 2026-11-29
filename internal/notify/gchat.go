package notify

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"strings"
)

type GoogleChat struct {
	webhookURL string
	client     *http.Client
}

func NewGoogleChat(webhookURL string) *GoogleChat {
	return &GoogleChat{
		webhookURL: webhookURL,
		client:     newWebhookClient(),
	}
}

func (g *GoogleChat) Send(ctx context.Context, p Payload) error {
	if err := postJSON(ctx, g.client, g.webhookURL, gchatMessageFor(p)); err != nil {
		return fmt.Errorf("notify: gchat: %w", err)
	}
	return nil
}

type gchatMessage struct {
	FallbackText string          `json:"fallbackText"`
	CardsV2      []gchatCardItem `json:"cardsV2"`
}

type gchatCardItem struct {
	CardID string    `json:"cardId"`
	Card   gchatCard `json:"card"`
}

type gchatCard struct {
	Header   gchatHeader    `json:"header"`
	Sections []gchatSection `json:"sections"`
}

type gchatHeader struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
}

type gchatSection struct {
	Header  string        `json:"header,omitempty"`
	Widgets []gchatWidget `json:"widgets"`
}

type gchatWidget struct {
	DecoratedText *gchatDecoratedText `json:"decoratedText,omitempty"`
	TextParagraph *gchatTextParagraph `json:"textParagraph,omitempty"`
}

type gchatDecoratedText struct {
	TopLabel string `json:"topLabel"`
	Text     string `json:"text"`
	WrapText bool   `json:"wrapText"`
}

type gchatTextParagraph struct {
	Text string `json:"text"`
}

// gchatMessageFor builds a Cards v2 message. The card header and widget text are parsed as HTML, so every
// value is escaped; the fallback text is plain text.
func gchatMessageFor(p Payload) gchatMessage {
	status := p.status()
	overview := []gchatWidget{gchatLabeled("Status", fmt.Sprintf(`<font color="%s"><b>%s</b></font>`, status.color(), html.EscapeString(string(status))))}
	if p.ErrorMessage != "" {
		overview = append(overview, gchatLabeled("Error", html.EscapeString(p.ErrorMessage)))
	}
	for _, f := range p.details() {
		overview = append(overview, gchatLabeled(f.label, html.EscapeString(f.value)))
	}
	sections := []gchatSection{{Widgets: overview}}

	if len(p.Actions) > 0 {
		lines := make([]string, len(p.Actions))
		for i, a := range p.Actions {
			lines[i] = html.EscapeString(a)
		}
		sections = append(sections, gchatSection{
			Header:  "Actions",
			Widgets: []gchatWidget{{TextParagraph: &gchatTextParagraph{Text: strings.Join(lines, "<br>")}}},
		})
	}

	footer := []gchatWidget{gchatLabeled("Date", html.EscapeString(p.occurredAt()))}
	if p.RequestID != "" {
		footer = append(footer, gchatLabeled("Request ID", html.EscapeString(p.RequestID)))
	}
	sections = append(sections, gchatSection{Widgets: footer})

	return gchatMessage{
		FallbackText: p.fallback(),
		CardsV2: []gchatCardItem{{
			CardID: "syncret",
			Card: gchatCard{
				Header:   gchatHeader{Title: html.EscapeString(p.title()), Subtitle: html.EscapeString(p.EventName)},
				Sections: sections,
			},
		}},
	}
}

func gchatLabeled(label, htmlText string) gchatWidget {
	return gchatWidget{DecoratedText: &gchatDecoratedText{TopLabel: label, Text: htmlText, WrapText: true}}
}

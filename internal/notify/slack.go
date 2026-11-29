package notify

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// Block Kit limits, in characters.
const (
	slackHeaderMax = 150
	slackFieldMax  = 2000
	slackTextMax   = 3000
)

// slackEscaper escapes the characters Slack treats as control sequences in message text.
var slackEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

type Slack struct {
	webhookURL string
	client     *http.Client
}

func NewSlack(webhookURL string) *Slack {
	return &Slack{
		webhookURL: webhookURL,
		client:     newWebhookClient(),
	}
}

func (s *Slack) Send(ctx context.Context, p Payload) error {
	if err := postJSON(ctx, s.client, s.webhookURL, slackMessageFor(p)); err != nil {
		return fmt.Errorf("notify: slack: %w", err)
	}
	return nil
}

type slackMessage struct {
	Text        string            `json:"text"`
	Blocks      []slackBlock      `json:"blocks"`
	Attachments []slackAttachment `json:"attachments"`
}

// slackAttachment carries the status color bar; its blocks hold the message body.
type slackAttachment struct {
	Color  string       `json:"color"`
	Blocks []slackBlock `json:"blocks"`
}

type slackBlock struct {
	Type     string      `json:"type"`
	Text     *slackText  `json:"text,omitempty"`
	Fields   []slackText `json:"fields,omitempty"`
	Elements []slackText `json:"elements,omitempty"`
}

type slackText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func slackMessageFor(p Payload) slackMessage {
	body := []slackBlock{slackSection("*" + slackEscaper.Replace(p.summary()) + "*")}

	if details := p.details(); len(details) > 0 {
		fields := make([]slackText, 0, len(details))
		for _, f := range details {
			fields = append(fields, slackMrkdwn(slackField(f.label, f.value, slackFieldMax)))
		}
		body = append(body, slackBlock{Type: "section", Fields: fields})
	}
	if len(p.Actions) > 0 {
		body = append(body, slackSection(slackField("Actions", strings.Join(p.Actions, "\n"), slackTextMax)))
	}
	if p.ErrorMessage != "" {
		body = append(body, slackSection(slackField("Error", p.ErrorMessage, slackTextMax)))
	}

	footer := p.occurredAt()
	if p.RequestID != "" {
		footer += "\nRequest ID " + p.RequestID
	}
	body = append(body, slackBlock{Type: "context", Elements: []slackText{slackMrkdwn(truncateEscaped(slackEscaper.Replace(footer), slackTextMax))}})

	// plain_text is not parsed for formatting, so the header is not escaped.
	header := slackBlock{Type: "header", Text: &slackText{Type: "plain_text", Text: truncate(p.title(), slackHeaderMax)}}
	return slackMessage{
		Text:        slackEscaper.Replace(p.fallback()),
		Blocks:      []slackBlock{header},
		Attachments: []slackAttachment{{Color: p.status().color(), Blocks: body}},
	}
}

func slackSection(text string) slackBlock {
	t := slackMrkdwn(text)
	return slackBlock{Type: "section", Text: &t}
}

func slackMrkdwn(text string) slackText {
	return slackText{Type: "mrkdwn", Text: text}
}

// slackField renders a bold label above an escaped value, within limit characters.
func slackField(label, value string, limit int) string {
	return truncateEscaped("*"+label+"*\n"+slackEscaper.Replace(value), limit)
}

// truncate shortens s to at most limit characters, ending with an ellipsis when cut.
func truncate(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit-1]) + "…"
}

// truncateEscaped is truncate for escaped text: it does not leave a partial entity such as "&am" before the ellipsis.
func truncateEscaped(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	cut := string(r[:limit-1])
	if amp := strings.LastIndex(cut, "&"); amp > strings.LastIndex(cut, ";") {
		cut = cut[:amp]
	}
	return cut + "…"
}

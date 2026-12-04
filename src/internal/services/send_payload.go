package services

import (
	"avan/internal/dto"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidSendPayload wraps every provider-specific validation failure so
// handlers can answer with a clear 400.
type ErrInvalidSendPayload struct{ Message string }

func (e ErrInvalidSendPayload) Error() string { return e.Message }

func invalid(message string) error { return ErrInvalidSendPayload{Message: message} }

func nonEmpty(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

func trimmedRecipients(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// NormalizeSend validates a request against the provider type and returns the
// canonical recipient/title/content/payload stored with the message.
func NormalizeSend(configType int32, req dto.SendRequest) (dto.NormalizedSend, error) {
	switch configType {
	case 0:
		if !nonEmpty(req.Recipient) {
			return dto.NormalizedSend{}, invalid("SMS payload requires `recipient`")
		}
		if !nonEmpty(req.Text, req.Description) {
			return dto.NormalizedSend{}, invalid("SMS payload requires `text`")
		}
		text := req.Text
		if text == "" {
			text = req.Description
		}
		payload, _ := json.Marshal(map[string]any{"recipient": strings.TrimSpace(req.Recipient), "text": text})
		return dto.NormalizedSend{Recipient: strings.TrimSpace(req.Recipient), Content: text, Payload: string(payload)}, nil

	case 1:
		recipients := trimmedRecipients(append([]string{req.Recipient}, req.Recipients...))
		if len(recipients) == 0 {
			return dto.NormalizedSend{}, invalid("email payload requires `recipient` or `recipients`")
		}
		for _, recipient := range recipients {
			if !strings.Contains(recipient, "@") {
				return dto.NormalizedSend{}, invalid(fmt.Sprintf("invalid email recipient: %s", recipient))
			}
		}
		if !nonEmpty(req.Title) {
			return dto.NormalizedSend{}, invalid("email payload requires `title` (subject)")
		}
		if !nonEmpty(req.Description) {
			return dto.NormalizedSend{}, invalid("email payload requires `description` (body)")
		}
		attachments := make([]map[string]string, 0, len(req.Attachments))
		for _, attachment := range req.Attachments {
			if !nonEmpty(attachment.Filename) {
				return dto.NormalizedSend{}, invalid("every attachment requires `filename`")
			}
			attachments = append(attachments, map[string]string{
				"filename":     attachment.Filename,
				"content_type": attachment.ContentType,
			})
		}
		payload, _ := json.Marshal(map[string]any{
			"recipients":  recipients,
			"cc":          trimmedRecipients(req.Cc),
			"bcc":         trimmedRecipients(req.Bcc),
			"reply_to":    strings.TrimSpace(req.ReplyTo),
			"title":       req.Title,
			"description": req.Description,
			"attachments": attachments,
		})
		return dto.NormalizedSend{
			Recipient: strings.Join(recipients, ", "),
			Title:     req.Title,
			Content:   req.Description,
			Payload:   string(payload),
		}, nil

	case 2:
		if !nonEmpty(req.RecipientID, req.Recipient) {
			return dto.NormalizedSend{}, invalid("telegram payload requires `recipient_id`")
		}
		if !nonEmpty(req.Description, req.Text) {
			return dto.NormalizedSend{}, invalid("telegram payload requires `description`")
		}
		text := req.Description
		if text == "" {
			text = req.Text
		}
		chatID := req.RecipientID
		if chatID == "" {
			chatID = req.Recipient
		}
		payload, _ := json.Marshal(map[string]any{
			"recipient_id": chatID,
			"description":  text,
			"keyboards":    req.Keyboards,
		})
		return dto.NormalizedSend{Recipient: chatID, Content: text, Payload: string(payload)}, nil

	case 3, 4, 5:
		if !nonEmpty(req.Text, req.Description) {
			return dto.NormalizedSend{}, invalid("payload requires `text` or `description`")
		}
		text := req.Text
		if text == "" {
			text = req.Description
		}
		payload, _ := json.Marshal(map[string]any{"recipient": req.Recipient, "text": text, "payload": req.Payload})
		return dto.NormalizedSend{Recipient: strings.TrimSpace(req.Recipient), Content: text, Payload: string(payload)}, nil
	}
	return dto.NormalizedSend{}, invalid("unsupported provider type")
}

// ProviderTypeName is used by API responses, Swagger and the dashboard.
func ProviderTypeName(configType int32) string {
	switch configType {
	case 0:
		return "sms"
	case 1:
		return "email"
	case 2:
		return "telegram"
	case 3:
		return "slack"
	case 4:
		return "webhook"
	case 5:
		return "test"
	}
	return "unknown"
}

var ErrMessageNotFound = errors.New("message not found")

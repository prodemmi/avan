package dto

import "time"

// MessageListFilters is shared by the dashboard and repository layers.
type MessageListFilters struct {
	WorkspaceID  int64
	ProviderID   *int64
	Recipient    *string
	Content      *string
	Status       *int16
	HasErrors    *bool
	UsedFallback *bool
	From         *time.Time
	To           *time.Time
	Page         int32
	Bucket       int32
}

type Attachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Data        string `json:"data,omitempty"`
}

// SendRequest is the union of every supported provider payload. The active
// provider type decides which fields are required.
type SendRequest struct {
	ProviderID int64      `json:"provider_id"`
	QuickSend  bool       `json:"quick_send"`
	Retry      bool       `json:"retry"`
	ScheduleAt *time.Time `json:"schedule_at"`

	Recipient  string   `json:"recipient"`
	Text       string   `json:"text"`
	Recipients []string `json:"recipients"`

	Title       string       `json:"title"`
	Description string       `json:"description"`
	Cc          []string     `json:"cc"`
	Bcc         []string     `json:"bcc"`
	ReplyTo     string       `json:"reply_to"`
	Attachments []Attachment `json:"attachments"`

	RecipientID string `json:"recipient_id"`
	Keyboards   any    `json:"keyboards"`
	Payload     any    `json:"payload"`
}

// NormalizedSend is the provider-agnostic result of validating a SendRequest.
type NormalizedSend struct {
	Recipient string
	Title     string
	Content   string
	Payload   string
}

// CreateMessageInput carries everything needed to persist one send attempt.
type CreateMessageInput struct {
	WorkspaceID    int64
	ProviderID     int64
	ApiKeyID       *int64
	Recipient      string
	Title          string
	Content        string
	Payload        string
	Retry          bool
	QuickSend      bool
	ScheduleAt     *time.Time
	IdempotencyKey string
	RequestHash    string
}

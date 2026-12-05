package notifiers

import (
	"avan/internal/db/sqlc"
	errlog "avan/internal/errorlog"
	"fmt"
	"mime"
	"net/smtp"
	"strings"
)

func (n Notifier) HandleEmailNotifier(provider sqlc.Provider, message sqlc.Message) error {
	// دریافت تنظیمات ایمیل از ProviderService
	emailConfig, err := n.ProviderService.GetEmailConfig(provider.ID)
	if err != nil {
		errlog.Error(err)
		return fmt.Errorf("failed to get email config: %w", err)
	}

	username := emailConfig.Username.String
	password := emailConfig.Password.String

	// احراز هویت SMTP (در صورت نیاز)
	var auth smtp.Auth
	if username != "" && password != "" {
		auth = smtp.PlainAuth("", username, password, emailConfig.SmtpHost)
	}

	// Keep provider titles in the email header and encode Persian subjects safely.
	subject := strings.NewReplacer("\r", " ", "\n", " ").Replace(message.Title)
	encodedSubject := mime.QEncoding.Encode("UTF-8", subject)
	msg := []byte(fmt.Sprintf(
		"From: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=\"UTF-8\"\r\n\r\n%s",
		emailConfig.FromEmail,
		encodedSubject,
		message.Content,
	))

	// ارسال ایمیل
	err = smtp.SendMail(
		fmt.Sprintf("%s:%d", emailConfig.SmtpHost, emailConfig.SmtpPort),
		auth,
		emailConfig.FromEmail,
		[]string{message.Recipient},
		msg,
	)
	if err != nil {
		errlog.Error(err)
		return fmt.Errorf("failed to send email: %w", err)
	}

	fmt.Println("Email successfully sent to:", message.Recipient)
	return nil
}

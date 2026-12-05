package notifiers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"avan/internal/db/sqlc"
	errlog "avan/internal/errorlog"
)

type TelegramMessage struct {
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
}

func (n Notifier) HandleTelegramNotifier(provider sqlc.Provider, message sqlc.Message) error {
	telegramConfig, err := n.ProviderService.GetTelegramConfig(provider.ID)
	if err != nil {
		errlog.Error(err)
		return err
	}

	token := telegramConfig.BotToken

	// ساختن payload پیام
	telegramMessage := TelegramMessage{
		ChatID: message.Recipient,
		Text:   message.Content,
	}
	payload, err := json.Marshal(telegramMessage)
	if err != nil {
		errlog.Error(err)
		return err
	}

	// Send directly to Telegram so the bot token is not disclosed to a third-party proxy.
	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", token)

	// ارسال درخواست HTTP
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(payload))
	if err != nil {
		errlog.Error(err)
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		errlog.Error(err)
		return err
	}
	defer resp.Body.Close()

	// بررسی وضعیت پاسخ
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to send message, status: %d", resp.StatusCode)
	}

	return nil
}

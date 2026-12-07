package providers

import (
	"encoding/json"
	"strconv"
	"strings"
)

type ProviderTemplate struct {
	ID             string
	Name           string
	ConfigType     string
	Region         string
	Description    string
	Documentation  string
	RequiredFields []string
	URL            string
	Method         string
	AuthKey        string
	AuthType       string
	BodyEncoding   string
	BodySchema     string
	SMTPHost       string
	SMTPPort       string
	SMTPUsername   string
}

var providerTemplates = []ProviderTemplate{
	{
		ID: "kavenegar", Name: "Kavenegar", ConfigType: "sms", Region: "داخل ایران",
		Description:    "درگاه پیامک REST مبتنی بر GET؛ پیش از ارسال، کلید API خود را وارد کنید.",
		Documentation:  "https://kavenegar.com/rest.html",
		RequiredFields: []string{"کلید API", "شماره گیرنده", "متن پیام"},
		URL:            "https://api.kavenegar.com/v1/$API-KEY/sms/send.json?receptor=$send_to&message=$message",
		Method:         "0", AuthKey: "API-KEY",
	},
	{
		ID: "melipayamak", Name: "Melipayamak", ConfigType: "sms", Region: "داخل ایران",
		Description:    "ارسال پیامک از طریق API امن با قالب form-urlencoded.",
		Documentation:  "https://www.melipayamak.com/api/sendsimplesms2/",
		RequiredFields: []string{"نام کاربری API", "گذرواژه یا کلید API", "شماره فرستنده", "شماره گیرنده", "متن پیام"},
		URL:            "https://rest.payamak-panel.com/api/SendSMS/SendSMS",
		Method:         "1", AuthKey: "password", AuthType: "token", BodyEncoding: "form",
		BodySchema: `{"username":"$username","password":"","to":"$send_to","from":"$sender","text":"$message"}`,
	},
	{
		ID: "twilio", Name: "Twilio SMS", ConfigType: "sms", Region: "بین‌المللی",
		Description:    "ارسال پیامک از طریق API پیام Twilio با احراز هویت Basic و کلید API.",
		Documentation:  "https://www.twilio.com/docs/messaging/api/message-resource",
		RequiredFields: []string{"شناسه حساب (SID)", "شناسه کلید API (SID)", "رمز کلید API", "شماره فرستنده"},
		URL:            "https://api.twilio.com/2010-04-01/Accounts/$account_sid/Messages.json",
		Method:         "1", AuthType: "basic", BodyEncoding: "form",
		BodySchema: `{"To":"$send_to","From":"$sender","Body":"$message"}`,
	},
	{
		ID: "sendgrid", Name: "SendGrid SMTP", ConfigType: "email", Region: "بین‌المللی",
		Description:    "ارسال ایمیل از طریق رله SMTP سرویس SendGrid.",
		Documentation:  "https://www.twilio.com/docs/sendgrid/for-developers/sending-email/getting-started-smtp",
		RequiredFields: []string{"کلید API (گذرواژه SMTP)", "ایمیل تأییدشدهٔ فرستنده"},
		SMTPHost:       "smtp.sendgrid.net", SMTPPort: "587", SMTPUsername: "apikey",
	},
	{
		ID: "slack", Name: "Slack Incoming Webhook", ConfigType: "slack", Region: "بین‌المللی",
		Description:    "ارسال متن پیام به یک کانال با وب‌هوک ورودی Slack.",
		Documentation:  "https://docs.slack.dev/messaging/sending-messages-using-incoming-webhooks",
		RequiredFields: []string{"نشانی وب‌هوک ورودی"},
	},
	{
		ID: "webhook", Name: "Custom Webhook", ConfigType: "webhook", Region: "بین‌المللی",
		Description:    "ارسال دادهٔ JSON پیام به نشانی اختصاصی شما.",
		RequiredFields: []string{"نشانی مقصد"},
	},
}

func AllProviderTemplates() []ProviderTemplate {
	return providerTemplates
}

func FindProviderTemplate(id string) (ProviderTemplate, bool) {
	for _, template := range providerTemplates {
		if template.ID == id {
			return template, true
		}
	}
	return ProviderTemplate{}, false
}

func PolicyListText(securityPolicy, key string) string {
	var policy struct {
		IPAllowlist     []string `json:"ip_allowlist"`
		APIKeyAllowlist []int64  `json:"api_key_allowlist"`
	}
	if err := json.Unmarshal([]byte(securityPolicy), &policy); err != nil {
		return ""
	}
	var entries []string
	switch key {
	case "ip_allowlist":
		entries = policy.IPAllowlist
	case "api_key_allowlist":
		for _, id := range policy.APIKeyAllowlist {
			entries = append(entries, strconv.FormatInt(id, 10))
		}
	default:
		return ""
	}
	return strings.Join(entries, "\n")
}

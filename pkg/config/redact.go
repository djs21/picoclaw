package config

import (
	"strings"

	"github.com/sipeed/picoclaw/pkg/redact"
)

// CollectSecrets returns all configured provider API keys and channel tokens
// for exact redaction registration.
func (c *Config) CollectSecrets() []string {
	if c == nil {
		return nil
	}
	var out []string
	add := func(s string) {
		if v := strings.TrimSpace(s); v != "" {
			out = append(out, v)
		}
	}
	addSecure := func(s SecureString) {
		add(s.String())
	}

	for _, m := range c.ModelList {
		if m == nil {
			continue
		}
		for _, k := range m.APIKeys {
			add(k.String())
		}
	}
	for _, k := range c.Tools.Web.Brave.APIKeys {
		add(k.String())
	}

	if c.Channels != nil {
		for _, bc := range c.Channels {
			if bc == nil || bc.extend == nil {
				continue
			}
			switch ch := bc.extend.(type) {
			case *TelegramSettings:
				addSecure(ch.Token)
			case *FeishuSettings:
				addSecure(ch.VerificationToken)
				addSecure(ch.EncryptKey)
				addSecure(ch.AppSecret)
			case *DiscordSettings:
				addSecure(ch.Token)
			case *SlackSettings:
				addSecure(ch.BotToken)
				addSecure(ch.AppToken)
			case *MatrixSettings:
				addSecure(ch.AccessToken)
			case *LINESettings:
				addSecure(ch.ChannelAccessToken)
				addSecure(ch.ChannelSecret)
			case *OneBotSettings:
				addSecure(ch.AccessToken)
			case *WeixinSettings:
				addSecure(ch.Token)
			case *PicoSettings:
				addSecure(ch.Token)
			case *PicoClientSettings:
				addSecure(ch.Token)
			case *VKSettings:
				addSecure(ch.Token)
			}
		}
	}

	return out
}

// RegisterRedactedSecrets refreshes pkg/redact with the config's current credentials.
func (c *Config) RegisterRedactedSecrets() {
	redact.SetSecrets(c.CollectSecrets())
}

package locale

import (
	"embed"
	"strings"

	"github.com/sharif102007/4x-ui/v2/logger"

	"github.com/gin-gonic/gin"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/pelletier/go-toml/v2"
	"golang.org/x/text/language"
)

var (
	i18nBundle   *i18n.Bundle
	LocalizerWeb *i18n.Localizer
	LocalizerBot *i18n.Localizer
)

type I18nType string

const (
	Bot I18nType = "bot"
	Web I18nType = "web"
)

type SettingService interface {
	GetTgLang() (string, error)
}

// InitLocalizer intentionally ignores browser, cookie and Telegram language
// settings. 4x-ui is English-only and loads only the en-US catalog.
func InitLocalizer(i18nFS embed.FS, _ SettingService) error {
	i18nBundle = i18n.NewBundle(language.MustParse("en-US"))
	i18nBundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)

	data, err := i18nFS.ReadFile("translation/translate.en_US.toml")
	if err != nil {
		return err
	}
	if _, err = i18nBundle.ParseMessageFileBytes(data, "translation/translate.en_US.toml"); err != nil {
		return err
	}

	LocalizerWeb = i18n.NewLocalizer(i18nBundle, "en-US")
	LocalizerBot = i18n.NewLocalizer(i18nBundle, "en-US")
	return nil
}

func createTemplateData(params []string, separator ...string) map[string]interface{} {
	sep := "=="
	if len(separator) > 0 {
		sep = separator[0]
	}
	templateData := make(map[string]interface{})
	for _, param := range params {
		parts := strings.SplitN(param, sep, 2)
		if len(parts) == 2 {
			templateData[parts[0]] = parts[1]
		}
	}
	return templateData
}

func I18n(i18nType I18nType, key string, params ...string) string {
	var localizer *i18n.Localizer
	switch i18nType {
	case Bot:
		localizer = LocalizerBot
	case Web:
		localizer = LocalizerWeb
	default:
		logger.Errorf("Invalid type for I18n: %s", i18nType)
		return ""
	}
	if localizer == nil {
		return key
	}
	msg, err := localizer.Localize(&i18n.LocalizeConfig{MessageID: key, TemplateData: createTemplateData(params)})
	if err != nil {
		logger.Errorf("Failed to localize message: %v", err)
		return key
	}
	return msg
}

func LocalizerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		LocalizerWeb = i18n.NewLocalizer(i18nBundle, "en-US")
		c.Set("localizer", LocalizerWeb)
		c.Set("I18n", I18n)
		c.Next()
	}
}

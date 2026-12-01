package i18n

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// D9：DEFAULT_LANGUAGE 只接受已支持的语言，不支持的值不改变回退语言。
func TestSetDefaultLang(t *testing.T) {
	prev := DefaultLang
	t.Cleanup(func() { DefaultLang = prev })

	SetDefaultLang("zh-CN")
	assert.Equal(t, LangZhCN, DefaultLang)
	assert.Equal(t, LangZhCN, GetLangFromContext(nil))

	SetDefaultLang("zh")
	assert.Equal(t, LangZhCN, DefaultLang)

	SetDefaultLang("fr")
	assert.Equal(t, LangZhCN, DefaultLang, "不支持的语言不应改变回退语言")

	SetDefaultLang("en")
	assert.Equal(t, LangEn, DefaultLang)
	assert.Equal(t, LangEn, ParseAcceptLanguage(""))
}

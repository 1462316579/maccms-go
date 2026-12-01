package i18n

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/i18n/gi18n"
)

func TestRedisInstallTranslationsAcrossLocales(t *testing.T) {
	translations := map[string]map[string]string{
		"zh-cn": {"install/redis_config": "Redis配置", "install/redis_optional": "可选"},
		"zh-tw": {"install/redis_config": "Redis設定", "install/redis_optional": "選填"},
		"en-us": {"install/redis_config": "Redis Configuration", "install/redis_optional": "Optional"},
		"ja-jp": {"install/redis_config": "Redis設定", "install/redis_optional": "任意"},
		"ko-kr": {"install/redis_config": "Redis 설정", "install/redis_optional": "선택 사항"},
		"fr-fr": {"install/redis_config": "Configuration Redis", "install/redis_optional": "Facultatif"},
		"de-de": {"install/redis_config": "Redis-Konfiguration", "install/redis_optional": "Optional"},
		"es-es": {"install/redis_config": "Configuración de Redis", "install/redis_optional": "Opcional"},
		"pt-pt": {"install/redis_config": "Configuração do Redis", "install/redis_optional": "Opcional"},
	}

	lang := newLang()
	t.Cleanup(func() { _ = os.RemoveAll(lang.dir) })
	if err := lang.Reload(); err != nil {
		t.Fatalf("reload catalogs: %v", err)
	}
	for code, want := range translations {
		for key, expected := range want {
			if got := lang.T(key, code); got != expected {
				t.Errorf("T(%q, %q) = %q, want %q", key, code, got, expected)
			}
			if got := lang.Manager().T(gi18n.WithLanguage(context.Background(), code), key); got != expected {
				t.Errorf("gi18n T(%q, %q) = %q, want %q", key, code, got, expected)
			}
		}
	}
}

func TestSetLangNormalizesAndRejectsUnknownLocale(t *testing.T) {
	lang := newLang()
	defer os.RemoveAll(lang.dir)

	lang.SetLang(" EN-US ")
	if got := lang.GetLang(); got != "en-us" {
		t.Fatalf("normalized language = %q, want en-us", got)
	}
	lang.SetLang("unknown")
	if got := lang.GetLang(); got != "en-us" {
		t.Fatalf("unknown language changed current locale to %q", got)
	}
}

func TestAllBuiltInCataloguesHaveRedisInstallStrings(t *testing.T) {
	lang := newLang()
	defer os.RemoveAll(lang.dir)
	if err := lang.Reload(); err != nil {
		t.Fatal(err)
	}

	keys := []string{
		"install/redis_config", "install/redis_optional", "install/redis_enabled",
		"install/redis_host", "install/redis_port", "install/redis_pass",
		"install/redis_pass_tip", "install/redis_perf_tip", "install/redis_test",
		"install/redis_test_tip", "install/redis_connect_err", "install/redis_connect_ok",
		"install/redis_required", "install/already_installed",
	}
	for _, locale := range lang.GetLanguages() {
		code := locale["code"]
		for _, key := range keys {
			if got := lang.T(key, code); got == key || strings.TrimSpace(got) == "" {
				t.Errorf("%s is untranslated for %s", key, code)
			}
		}
	}
}

func TestInterfacePasswordResetLabelIsTranslatedInEveryLocale(t *testing.T) {
	lang := newLang()
	defer os.RemoveAll(lang.dir)
	if err := lang.Reload(); err != nil {
		t.Fatal(err)
	}
	for _, locale := range lang.GetLanguages() {
		code := locale["code"]
		if got := lang.T("admin/system/configinterface/pass_reset", code); got == "admin/system/configinterface/pass_reset" {
			t.Errorf("password reset label is untranslated for %s", code)
		}
	}
}

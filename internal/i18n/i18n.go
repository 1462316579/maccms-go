package i18n

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/i18n/gi18n"

	"maccms-go/lang"
)

// Lang is a thin adapter over GoFrame's gi18n (g11n) manager. The embedded
// language packs, menu translations, Go-specific overrides and optional
// external JSON files are merged into a generated catalogue directory which
// is handed to gi18n with SetPath(). All actual lookups are performed by
// gi18n; this type only owns catalogue loading and the legacy helper API.
type Lang struct {
	mu           sync.RWMutex
	code         string
	data         map[string]map[string]string
	externalDirs []string
	dir          string
	manager      *gi18n.Manager
}

var instance *Lang

func GetInstance() *Lang {
	if instance == nil {
		instance = newLang()
	}
	return instance
}

func newLang() *Lang {
	l := &Lang{
		code: "zh-cn",
		data: make(map[string]map[string]string),
		externalDirs: []string{
			"resource/lang",
			"lang_json",
			"i18n",
		},
	}
	if err := l.Reload(); err != nil {
		// A broken catalogue must not prevent the server from booting;
		// gi18n simply returns the key when no translation exists.
		fmt.Fprintf(os.Stderr, "i18n: build catalogue failed: %v\n", err)
	}
	return l
}

// ResetInstance is used primarily by tests that need a fresh Lang instance.
func ResetInstance() {
	if instance != nil {
		_ = os.RemoveAll(instance.dir)
	}
	instance = nil
}

// Manager exposes the underlying gi18n manager for callers that need the full
// GoFrame i18n API (for example TranslateFormat with a context language).
func (l *Lang) Manager() *gi18n.Manager {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.manager
}

func (l *Lang) SetLang(code string) {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return
	}
	if _, ok := l.data[code]; !ok {
		return
	}
	l.mu.Lock()
	l.code = code
	l.mu.Unlock()
}

func (l *Lang) GetLang() string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.code
}

// T translates key using gi18n. Language is passed through the context so no
// global manager state is mutated and concurrent requests may use different
// languages. Missing keys fall back to zh-cn, then to the key itself.
func (l *Lang) T(key string, langCode ...string) string {
	l.mu.RLock()
	code := l.code
	l.mu.RUnlock()
	if len(langCode) > 0 && langCode[0] != "" {
		code = strings.ToLower(strings.TrimSpace(langCode[0]))
	}
	if l.hasKey(code, key) {
		if m := l.Manager(); m != nil {
			translated := m.T(gi18n.WithLanguage(context.Background(), code), key)
			if translated != key {
				return translated
			}
		}
		return l.direct(code, key)
	}
	if l.hasKey("zh-cn", key) {
		if m := l.Manager(); m != nil {
			translated := m.T(gi18n.WithLanguage(context.Background(), "zh-cn"), key)
			if translated != key {
				return translated
			}
		}
		return l.direct("zh-cn", key)
	}
	return key
}

func (l *Lang) hasKey(code, key string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	_, ok := l.data[code][key]
	return ok
}

func (l *Lang) direct(code, key string) string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.data[code][key]
}

// Reload rebuilds the merged catalogue and re configures gi18n. Embedded Go
// translations are loaded first, then optional external JSON lang files from
// resource/lang/ etc. are merged on top so operators can override strings
// without recompiling.
func (l *Lang) Reload() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.dir == "" {
		dir, err := os.MkdirTemp("", "maccms-g11n-")
		if err != nil {
			return err
		}
		l.dir = dir
	}

	l.data = make(map[string]map[string]string)
	l.loadInternalLocked()
	l.loadExternalLocked()

	for code, translations := range l.data {
		buf, err := json.Marshal(translations)
		if err != nil {
			return fmt.Errorf("encode language %s: %w", code, err)
		}
		path := filepath.Join(l.dir, code+".json")
		if err := os.WriteFile(path, buf, 0644); err != nil {
			return fmt.Errorf("write language catalogue %s: %w", path, err)
		}
	}

	if l.manager == nil {
		l.manager = gi18n.New(gi18n.Options{Path: l.dir, Language: "zh-cn"})
		return nil
	}
	// SetPath resets gi18n's cached data so the new files take effect at once.
	return l.manager.SetPath(l.dir)
}

func (l *Lang) loadInternalLocked() {
	langMaps := map[string]map[string]string{
		"zh-cn": lang.ZhCnMap,
		"zh-tw": lang.ZhTwMap,
		"en-us": lang.EnUsMap,
		"ja-jp": lang.JaJpMap,
		"ko-kr": lang.KoKrMap,
		"fr-fr": lang.FrFrMap,
		"de-de": lang.DeDeMap,
		"es-es": lang.EsEsMap,
		"pt-pt": lang.PtPtMap,
	}

	for code, src := range langMaps {
		cp := make(map[string]string, len(src))
		for k, v := range src {
			cp[k] = v
		}
		l.data[code] = cp
	}
	// Merge menu name translations (Chinese-name keys → localized values)
	for code, menuMap := range lang.MenuTranslations {
		if translations, ok := l.data[code]; ok {
			for k, v := range menuMap {
				translations[k] = v
			}
		}
	}
	l.applyGoOverridesLocked()
}

func (l *Lang) applyGoOverridesLocked() {
	for code, overrides := range goOverrides {
		if translations, ok := l.data[code]; ok {
			delete(translations, "install/php")
			delete(translations, "install/php_version")
			for k, v := range overrides {
				translations[k] = v
			}
		}
	}
	// Merge UI-specific overrides (index template strings, etc.)
	for code, overrides := range uiOverrides {
		if translations, ok := l.data[code]; ok {
			for k, v := range overrides {
				translations[k] = v
			}
		}
	}
}

// loadExternalLocked loads JSON files from external directories. Any file
// named exactly `<lang>.json` (e.g. zh-cn.json) is merged into the language
// map, overriding embedded defaults of the same key.
func (l *Lang) loadExternalLocked() {
	candidates := []string{}
	resolve := func(base string) string {
		if exe, err := os.Executable(); err == nil {
			f := filepath.Join(filepath.Dir(exe), base)
			if st, err := os.Stat(f); err == nil && st.IsDir() {
				return f
			}
		}
		if wd, err := os.Getwd(); err == nil {
			f := filepath.Join(wd, base)
			if st, err := os.Stat(f); err == nil && st.IsDir() {
				return f
			}
		}
		return ""
	}
	for _, rel := range l.externalDirs {
		if full := resolve(rel); full != "" {
			candidates = append(candidates, full)
		}
	}
	for _, dir := range candidates {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if !strings.HasSuffix(strings.ToLower(name), ".json") {
				continue
			}
			langCode := strings.TrimSuffix(strings.TrimSuffix(name, ".json"), ".JSON")
			langCode = strings.ToLower(langCode)
			path := filepath.Join(dir, name)
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
				data = data[3:]
			}
			m := map[string]string{}
			if err := json.Unmarshal(data, &m); err != nil {
				var loose map[string]interface{}
				if err2 := json.Unmarshal(data, &loose); err2 != nil {
					continue
				}
				m = map[string]string{}
				for k, v := range loose {
					m[k] = fmt.Sprintf("%v", v)
				}
			}
			existing, ok := l.data[langCode]
			if !ok {
				existing = map[string]string{}
				l.data[langCode] = existing
			}
			for k, v := range m {
				existing[k] = v
			}
		}
	}
}

func (l *Lang) Tf(key string, args ...interface{}) string {
	translated := l.T(key)
	for i, arg := range args {
		translated = strings.ReplaceAll(translated, "{"+string(rune('0'+i))+"}", toString(arg))
	}
	for _, arg := range args {
		idx := strings.Index(translated, "%s")
		if idx >= 0 {
			translated = translated[:idx] + toString(arg) + translated[idx+2:]
		}
	}
	return translated
}

func toString(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return fmt.Sprintf("%d", val)
	case float32, float64:
		return fmt.Sprintf("%v", val)
	case bool:
		return fmt.Sprintf("%t", val)
	default:
		return fmt.Sprintf("%v", val)
	}
}

func (l *Lang) GetLanguages() []map[string]string {
	return []map[string]string{
		{"code": "zh-cn", "name": "简体中文", "flag": "🇨🇳"},
		{"code": "zh-tw", "name": "繁體中文", "flag": "🇨🇳"},
		{"code": "en-us", "name": "English", "flag": "🇺🇸"},
		{"code": "ja-jp", "name": "日本語", "flag": "🇯🇵"},
		{"code": "ko-kr", "name": "한국어", "flag": "🇰🇷"},
		{"code": "fr-fr", "name": "Français", "flag": "🇫🇷"},
		{"code": "de-de", "name": "Deutsch", "flag": "🇩🇪"},
		{"code": "es-es", "name": "Español", "flag": "🇪🇸"},
		{"code": "pt-pt", "name": "Português", "flag": "🇵🇹"},
	}
}

// RegisterLang registers a new language or overwrites an existing one at
// runtime, then refreshes the gi18n catalogue.
func RegisterLang(code string, translations map[string]string) {
	// The code becomes part of a generated file name; never allow traversal.
	if code == "" || strings.ContainsAny(code, `/\`) || strings.Contains(code, "..") {
		return
	}
	instance := GetInstance()
	instance.mu.Lock()
	cp := make(map[string]string, len(translations))
	for k, v := range translations {
		cp[k] = v
	}
	instance.data[code] = cp
	var err error
	if instance.dir != "" {
		buf, e := json.Marshal(cp)
		if e != nil {
			err = e
		} else {
			err = os.WriteFile(filepath.Join(instance.dir, code+".json"), buf, 0644)
		}
	}
	instance.mu.Unlock()
	if err == nil && instance.manager != nil {
		_ = instance.manager.SetPath(instance.dir)
	}
}

// goOverrides patches PHP-era translation keys with Go-specific vocabulary.
var goOverrides = map[string]map[string]string{
	"zh-cn": {
		"install/already_installed": "系统已安装，安装向导不可再次访问",
		"install/redis_config":      "Redis配置",
		"install/redis_optional":    "可选",
		"install/redis_enabled":     "启用Redis",
		"install/redis_host":        "Redis地址",
		"install/redis_port":        "Redis端口",
		"install/redis_pass":        "Redis密码",
		"install/redis_pass_tip":    "Redis密码（如未设置则留空）",
		"install/redis_db":          "Redis数据库编号",
		"install/redis_perf_tip":    "启用Redis缓存以改善系统性能",
		"install/redis_test":        "测试Redis连接",
		"install/redis_test_tip":    "请先测试Redis连接",
		"install/redis_connect_err": "Redis连接失败",
		"install/redis_connect_ok":  "Redis连接成功",
		"install/redis_required":    "Go版本仅支持Redis缓存，请启用Redis",
		"install/go":                "Go版本",
		"install/go_version":        "1.20+",
		"drama_module":              "短剧",
		"vodplayer/title":           "播放器管理",
		"artsource":                 "小说源",
		"mangasource":               "漫画源",
		"vod_type":                  "视频分类",
		"art_type":                  "小说分类",
		"manga_type":                "漫画分类",
		"drama_type":                "短剧分类",
		"drama_name":                "短剧名称",
		"drama_id":                  "短剧ID",
		"drama_data":                "短剧数据",
		"drama_add":                 "添加短剧",
		"drama_chapter":             "短剧章节",
		"back":                      "返回",
	},
	"zh-tw": {
		"install/already_installed": "系統已安裝，無法再次使用安裝精靈",
		"install/redis_config":      "Redis設定",
		"install/redis_optional":    "選填",
		"install/redis_enabled":     "啟用Redis",
		"install/redis_host":        "Redis位址",
		"install/redis_port":        "Redis連接埠",
		"install/redis_pass":        "Redis密碼",
		"install/redis_pass_tip":    "Redis密碼（未設定則留空）",
		"install/redis_db":          "Redis資料庫編號",
		"install/redis_perf_tip":    "啟用Redis快取以改善系統效能",
		"install/redis_test":        "測試Redis連線",
		"install/redis_test_tip":    "請先測試Redis連線",
		"install/redis_connect_err": "Redis連線失敗",
		"install/redis_connect_ok":  "Redis連線成功",
		"install/redis_required":    "Go版本僅支援Redis快取，請啟用Redis",
		"install/go":                "Go版本",
		"install/go_version":        "1.20+",
		"drama_module":              "短劇",
		"vodplayer/title":           "播放器管理",
		"artsource":                 "小說源",
		"mangasource":               "漫畫源",
		"vod_type":                  "視頻分類",
		"art_type":                  "小說分類",
		"manga_type":                "漫畫分類",
		"drama_type":                "短劇分類",
		"drama_name":                "短劇名稱",
		"drama_id":                  "短劇ID",
		"drama_data":                "短劇數據",
		"drama_add":                 "添加短劇",
		"drama_chapter":             "短劇章節",
		"back":                      "返回",
	},
	"en-us": {
		"install/already_installed": "The system is already installed. The installer is unavailable.",
		"install/redis_config":      "Redis Configuration",
		"install/redis_optional":    "Optional",
		"install/redis_enabled":     "Enable Redis",
		"install/redis_host":        "Redis Host",
		"install/redis_port":        "Redis Port",
		"install/redis_pass":        "Redis Password",
		"install/redis_pass_tip":    "Leave blank if no password is configured",
		"install/redis_db":          "Redis Database",
		"install/redis_perf_tip":    "Enable Redis caching to improve performance",
		"install/redis_test":        "Test Redis Connection",
		"install/redis_test_tip":    "Test the Redis connection before continuing",
		"install/redis_connect_err": "Redis connection failed",
		"install/redis_connect_ok":  "Redis connection successful",
		"install/redis_required":    "The Go version requires Redis caching. Please enable Redis",
		"install/go":                "Go Version",
		"install/go_version":        "1.20+",
		"drama_module":              "Short Drama",
		"vodplayer/title":           "Player Management",
		"artsource":                 "Novel Source",
		"mangasource":               "Manga Source",
		"vod_type":                  "Video Category",
		"art_type":                  "Novel Category",
		"manga_type":                "Manga Category",
		"drama_type":                "Short Drama Category",
		"drama_name":                "Drama Name",
		"drama_id":                  "Drama ID",
		"drama_data":                "Drama Data",
		"drama_add":                 "Add Drama",
		"drama_chapter":             "Drama Chapter",
		"back":                      "Back",
	},
	"ja-jp": {
		"install/already_installed": "システムはインストール済みです。インストーラーは利用できません。",
		"install/redis_config":      "Redis設定",
		"install/redis_optional":    "任意",
		"install/redis_enabled":     "Redisを有効にする",
		"install/redis_host":        "Redisホスト",
		"install/redis_port":        "Redisポート",
		"install/redis_pass":        "Redisパスワード",
		"install/redis_pass_tip":    "パスワード未設定の場合は空欄にしてください",
		"install/redis_db":          "Redisデータベース",
		"install/redis_perf_tip":    "Redisキャッシュを有効にして性能を向上します",
		"install/redis_test":        "Redis接続をテスト",
		"install/redis_test_tip":    "続行する前にRedis接続をテストしてください",
		"install/redis_connect_err": "Redis接続に失敗しました",
		"install/redis_connect_ok":  "Redis接続に成功しました",
		"install/redis_required":    "Go版ではRedisキャッシュが必要です。Redisを有効にしてください",
		"install/go":                "Goバージョン",
		"install/go_version":        "1.20+",
		"drama_module":              "短編ドラマ",
		"vodplayer/title":           "プレーヤー管理",
		"artsource":                 "小説ソース",
		"mangasource":               "漫画ソース",
		"vod_type":                  "ビデオカテゴリ",
		"art_type":                  "小説カテゴリ",
		"manga_type":                "漫画カテゴリ",
		"drama_type":                "ドラマカテゴリ",
		"drama_name":                "ドラマ名",
		"drama_id":                  "ドラマID",
		"drama_data":                "ドラマデータ",
		"drama_add":                 "ドラマ追加",
		"drama_chapter":             "ドラマチャプター",
		"back":                      "戻る",
	},
	"ko-kr": {
		"install/already_installed": "시스템이 이미 설치되어 설치 프로그램을 사용할 수 없습니다.",
		"install/redis_config":      "Redis 설정",
		"install/redis_optional":    "선택 사항",
		"install/redis_enabled":     "Redis 사용",
		"install/redis_host":        "Redis 호스트",
		"install/redis_port":        "Redis 포트",
		"install/redis_pass":        "Redis 비밀번호",
		"install/redis_pass_tip":    "비밀번호가 설정되지 않았다면 비워 두세요",
		"install/redis_db":          "Redis 데이터베이스",
		"install/redis_perf_tip":    "Redis 캐시를 사용하여 성능을 개선합니다",
		"install/redis_test":        "Redis 연결 테스트",
		"install/redis_test_tip":    "계속하기 전에 Redis 연결을 테스트하세요",
		"install/redis_connect_err": "Redis 연결에 실패했습니다",
		"install/redis_connect_ok":  "Redis 연결에 성공했습니다",
		"install/redis_required":    "Go 버전은 Redis 캐시가 필요합니다. Redis를 사용 설정하세요",
		"install/go":                "Go 버전",
		"install/go_version":        "1.20+",
		"drama_module":              "단편 드라마",
		"vodplayer/title":           "플레이어 관리",
		"artsource":                 "소설 소스",
		"mangasource":               "만화 소스",
		"vod_type":                  "비디오 카테고리",
		"art_type":                  "소설 카테고리",
		"manga_type":                "만화 카테고리",
		"drama_type":                "드라마 카테고리",
		"drama_name":                "드라마 이름",
		"drama_id":                  "드라마 ID",
		"drama_data":                "드라마 데이터",
		"drama_add":                 "드라마 추가",
		"drama_chapter":             "드라마 챕터",
		"back":                      "뒤로",
	},
	"fr-fr": {
		"install/already_installed": "Le système est déjà installé. L’installation ne peut pas être relancée.",
		"install/redis_config":      "Configuration Redis",
		"install/redis_optional":    "Facultatif",
		"install/redis_enabled":     "Activer Redis",
		"install/redis_host":        "Hôte Redis",
		"install/redis_port":        "Port Redis",
		"install/redis_pass":        "Mot de passe Redis",
		"install/redis_pass_tip":    "Laisser vide si aucun mot de passe n’est défini",
		"install/redis_db":          "Base de données Redis",
		"install/redis_perf_tip":    "Activer le cache Redis pour améliorer les performances",
		"install/redis_test":        "Tester la connexion Redis",
		"install/redis_test_tip":    "Testez la connexion Redis avant de continuer",
		"install/redis_connect_err": "Échec de la connexion Redis",
		"install/redis_connect_ok":  "Connexion Redis réussie",
		"install/redis_required":    "La version Go nécessite le cache Redis. Veuillez activer Redis",
		"install/go":                "Version Go",
		"install/go_version":        "1.20+",
		"drama_module":              "Série courte",
		"vodplayer/title":           "Gestion du lecteur",
		"artsource":                 "Source Roman",
		"mangasource":               "Source Manga",
		"vod_type":                  "Catégorie Vidéo",
		"art_type":                  "Catégorie Roman",
		"manga_type":                "Catégorie Manga",
		"drama_type":                "Catégorie Série",
		"drama_name":                "Nom Série",
		"drama_id":                  "ID Série",
		"drama_data":                "Données Série",
		"drama_add":                 "Ajouter Série",
		"drama_chapter":             "Chapitre Série",
		"back":                      "Retour",
	},
	"de-de": {
		"install/already_installed": "Das System ist bereits installiert. Der Installer ist nicht verfügbar.",
		"install/redis_config":      "Redis-Konfiguration",
		"install/redis_optional":    "Optional",
		"install/redis_enabled":     "Redis aktivieren",
		"install/redis_host":        "Redis-Host",
		"install/redis_port":        "Redis-Port",
		"install/redis_pass":        "Redis-Passwort",
		"install/redis_pass_tip":    "Leer lassen, wenn kein Passwort festgelegt ist",
		"install/redis_db":          "Redis-Datenbank",
		"install/redis_perf_tip":    "Redis-Cache aktivieren, um die Leistung zu verbessern",
		"install/redis_test":        "Redis-Verbindung testen",
		"install/redis_test_tip":    "Testen Sie die Redis-Verbindung, bevor Sie fortfahren",
		"install/redis_connect_err": "Redis-Verbindung fehlgeschlagen",
		"install/redis_connect_ok":  "Redis-Verbindung erfolgreich",
		"install/redis_required":    "Die Go-Version benötigt Redis-Caching. Bitte aktivieren Sie Redis",
		"install/go":                "Go-Version",
		"install/go_version":        "1.20+",
		"drama_module":              "Kurzserie",
		"vodplayer/title":           "Player-Verwaltung",
		"artsource":                 "Romanquelle",
		"mangasource":               "Manga-Quelle",
		"vod_type":                  "Video-Kategorie",
		"art_type":                  "Roman-Kategorie",
		"manga_type":                "Manga-Kategorie",
		"drama_type":                "Serien-Kategorie",
		"drama_name":                "Serienname",
		"drama_id":                  "Serien-ID",
		"drama_data":                "Seriendaten",
		"drama_add":                 "Serie hinzufügen",
		"drama_chapter":             "Serienkapitel",
		"back":                      "Zurück",
	},
	"es-es": {
		"install/already_installed": "El sistema ya está instalado. El instalador no está disponible.",
		"install/redis_config":      "Configuración de Redis",
		"install/redis_optional":    "Opcional",
		"install/redis_enabled":     "Activar Redis",
		"install/redis_host":        "Host de Redis",
		"install/redis_port":        "Puerto de Redis",
		"install/redis_pass":        "Contraseña de Redis",
		"install/redis_pass_tip":    "Déjelo vacío si no configuró una contraseña",
		"install/redis_db":          "Base de datos de Redis",
		"install/redis_perf_tip":    "Active la caché de Redis para mejorar el rendimiento",
		"install/redis_test":        "Probar conexión Redis",
		"install/redis_test_tip":    "Pruebe la conexión Redis antes de continuar",
		"install/redis_connect_err": "Error de conexión con Redis",
		"install/redis_connect_ok":  "Conexión con Redis correcta",
		"install/redis_required":    "La versión Go requiere la caché Redis. Active Redis",
		"install/go":                "Versión Go",
		"install/go_version":        "1.20+",
		"drama_module":              "Drama corto",
		"vodplayer/title":           "Gestión del reproductor",
		"artsource":                 "Fuente Novela",
		"mangasource":               "Fuente Manga",
		"vod_type":                  "Categoría Video",
		"art_type":                  "Categoría Novela",
		"manga_type":                "Categoría Manga",
		"drama_type":                "Categoría Drama",
		"drama_name":                "Nombre Drama",
		"drama_id":                  "ID Drama",
		"drama_data":                "Datos Drama",
		"drama_add":                 "Añadir Drama",
		"drama_chapter":             "Capítulo Drama",
		"back":                      "Volver",
	},
	"pt-pt": {
		"install/already_installed": "O sistema já está instalado. O instalador não está disponível.",
		"install/redis_config":      "Configuração do Redis",
		"install/redis_optional":    "Opcional",
		"install/redis_enabled":     "Ativar Redis",
		"install/redis_host":        "Endereço do Redis",
		"install/redis_port":        "Porta do Redis",
		"install/redis_pass":        "Palavra-passe do Redis",
		"install/redis_pass_tip":    "Deixe em branco se não houver palavra-passe configurada",
		"install/redis_db":          "Base de dados do Redis",
		"install/redis_perf_tip":    "Ative a cache Redis para melhorar o desempenho",
		"install/redis_test":        "Testar ligação ao Redis",
		"install/redis_test_tip":    "Teste a ligação ao Redis antes de continuar",
		"install/redis_connect_err": "Falha na ligação ao Redis",
		"install/redis_connect_ok":  "Ligação ao Redis bem-sucedida",
		"install/redis_required":    "A versão Go requer cache Redis. Ative o Redis",
		"install/go":                "Versão Go",
		"install/go_version":        "1.20+",
		"drama_module":              "Série curta",
		"vodplayer/title":           "Gestão do player",
		"artsource":                 "Fonte Romance",
		"mangasource":               "Fonte Manga",
		"vod_type":                  "Categoria Vídeo",
		"art_type":                  "Categoria Romance",
		"manga_type":                "Categoria Manga",
		"drama_type":                "Categoria Série",
		"drama_name":                "Nome Série",
		"drama_id":                  "ID Série",
		"drama_data":                "Dados Série",
		"drama_add":                 "Adicionar Série",
		"drama_chapter":             "Capítulo Série",
		"back":                      "Voltar",
	},
}

func LangT(key string, langCode ...string) string {
	return GetInstance().T(key, langCode...)
}

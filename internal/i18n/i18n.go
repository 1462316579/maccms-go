package i18n

import (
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
	code := l.code
	if len(langCode) > 0 && langCode[0] != "" {
		code = langCode[0]
	}
	if l.hasKey(code, key) {
		if m := l.Manager(); m != nil {
			return m.T(gi18n.WithLanguage(nil, code), key)
		}
		return l.direct(code, key)
	}
	if l.hasKey("zh-cn", key) {
		if m := l.Manager(); m != nil {
			return m.T(gi18n.WithLanguage(nil, "zh-cn"), key)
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
		"install/go":         "Go版本",
		"install/go_version": "1.20+",
		"drama_module":       "短剧",
		"vodplayer/title":    "播放器管理",
		"artsource":          "小说源",
		"mangasource":        "漫画源",
		"vod_type":           "视频分类",
		"art_type":           "小说分类",
		"manga_type":         "漫画分类",
		"drama_type":         "短剧分类",
		"drama_name":         "短剧名称",
		"drama_id":           "短剧ID",
		"drama_data":         "短剧数据",
		"drama_add":          "添加短剧",
		"drama_chapter":      "短剧章节",
	},
	"zh-tw": {
		"install/go":         "Go版本",
		"install/go_version": "1.20+",
		"drama_module":       "短劇",
		"vodplayer/title":    "播放器管理",
		"artsource":          "小說源",
		"mangasource":        "漫畫源",
		"vod_type":           "視頻分類",
		"art_type":           "小說分類",
		"manga_type":         "漫畫分類",
		"drama_type":         "短劇分類",
		"drama_name":         "短劇名稱",
		"drama_id":           "短劇ID",
		"drama_data":         "短劇數據",
		"drama_add":          "添加短劇",
		"drama_chapter":      "短劇章節",
	},
	"en-us": {
		"install/go":         "Go Version",
		"install/go_version": "1.20+",
		"drama_module":       "Short Drama",
		"vodplayer/title":    "Player Management",
		"artsource":          "Novel Source",
		"mangasource":        "Manga Source",
		"vod_type":           "Video Category",
		"art_type":           "Novel Category",
		"manga_type":         "Manga Category",
		"drama_type":         "Short Drama Category",
		"drama_name":         "Drama Name",
		"drama_id":           "Drama ID",
		"drama_data":         "Drama Data",
		"drama_add":          "Add Drama",
		"drama_chapter":      "Drama Chapter",
	},
	"ja-jp": {
		"install/go":         "Goバージョン",
		"install/go_version": "1.20+",
		"drama_module":       "短編ドラマ",
		"vodplayer/title":    "プレーヤー管理",
		"artsource":          "小説ソース",
		"mangasource":        "漫画ソース",
		"vod_type":           "ビデオカテゴリ",
		"art_type":           "小説カテゴリ",
		"manga_type":         "漫画カテゴリ",
		"drama_type":         "ドラマカテゴリ",
		"drama_name":         "ドラマ名",
		"drama_id":           "ドラマID",
		"drama_data":         "ドラマデータ",
		"drama_add":          "ドラマ追加",
		"drama_chapter":      "ドラマチャプター",
	},
	"ko-kr": {
		"install/go":         "Go 버전",
		"install/go_version": "1.20+",
		"drama_module":       "단편 드라마",
		"vodplayer/title":    "플레이어 관리",
		"artsource":          "소설 소스",
		"mangasource":        "만화 소스",
		"vod_type":           "비디오 카테고리",
		"art_type":           "소설 카테고리",
		"manga_type":         "만화 카테고리",
		"drama_type":         "드라마 카테고리",
		"drama_name":         "드라마 이름",
		"drama_id":           "드라마 ID",
		"drama_data":         "드라마 데이터",
		"drama_add":          "드라마 추가",
		"drama_chapter":      "드라마 챕터",
	},
	"fr-fr": {
		"install/go":         "Version Go",
		"install/go_version": "1.20+",
		"drama_module":       "Série courte",
		"vodplayer/title":    "Gestion du lecteur",
		"artsource":          "Source Roman",
		"mangasource":        "Source Manga",
		"vod_type":           "Catégorie Vidéo",
		"art_type":           "Catégorie Roman",
		"manga_type":         "Catégorie Manga",
		"drama_type":         "Catégorie Série",
		"drama_name":         "Nom Série",
		"drama_id":           "ID Série",
		"drama_data":         "Données Série",
		"drama_add":          "Ajouter Série",
		"drama_chapter":      "Chapitre Série",
	},
	"de-de": {
		"install/go":         "Go-Version",
		"install/go_version": "1.20+",
		"drama_module":       "Kurzserie",
		"vodplayer/title":    "Player-Verwaltung",
		"artsource":          "Romanquelle",
		"mangasource":        "Manga-Quelle",
		"vod_type":           "Video-Kategorie",
		"art_type":           "Roman-Kategorie",
		"manga_type":         "Manga-Kategorie",
		"drama_type":         "Serien-Kategorie",
		"drama_name":         "Serienname",
		"drama_id":           "Serien-ID",
		"drama_data":         "Seriendaten",
		"drama_add":          "Serie hinzufügen",
		"drama_chapter":      "Serienkapitel",
	},
	"es-es": {
		"install/go":         "Versión Go",
		"install/go_version": "1.20+",
		"drama_module":       "Drama corto",
		"vodplayer/title":    "Gestión del reproductor",
		"artsource":          "Fuente Novela",
		"mangasource":        "Fuente Manga",
		"vod_type":           "Categoría Video",
		"art_type":           "Categoría Novela",
		"manga_type":         "Categoría Manga",
		"drama_type":         "Categoría Drama",
		"drama_name":         "Nombre Drama",
		"drama_id":           "ID Drama",
		"drama_data":         "Datos Drama",
		"drama_add":          "Añadir Drama",
		"drama_chapter":      "Capítulo Drama",
	},
	"pt-pt": {
		"install/go":         "Versão Go",
		"install/go_version": "1.20+",
		"drama_module":       "Série curta",
		"vodplayer/title":    "Gestão do player",
		"artsource":          "Fonte Romance",
		"mangasource":        "Fonte Manga",
		"vod_type":           "Categoria Vídeo",
		"art_type":           "Categoria Romance",
		"manga_type":         "Categoria Manga",
		"drama_type":         "Categoria Série",
		"drama_name":         "Nome Série",
		"drama_id":           "ID Série",
		"drama_data":         "Dados Série",
		"drama_add":          "Adicionar Série",
		"drama_chapter":      "Capítulo Série",
	},
}

func LangT(key string, langCode ...string) string {
	return GetInstance().T(key, langCode...)
}

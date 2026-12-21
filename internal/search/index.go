package search

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/blevesearch/bleve/v2"
	"github.com/blevesearch/bleve/v2/mapping"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/season"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

// VodFields 是索引中保存并返回给搜索接口的字段集合。
var VodFields = []string{
	"vod_id", "vod_name", "vod_sub", "vod_en", "vod_letter",
	"vod_pic", "vod_remarks", "vod_level", "vod_time",
	"vod_hits", "vod_score", "vod_status", "type_id", "type_id_1",
	"series_name", "season_num",
}

var (
	mu       sync.RWMutex
	index    bleve.Index
	indexErr error
	rootDir  string
	state    syncState
)

type syncState struct {
	LastVodTime int64 `json:"last_vod_time"`
	LastSyncAt  int64 `json:"last_sync_at"`
}

// Init 启动内置 Bleve 索引。索引文件保存在程序目录下的 runtime/search。
// 初始化失败不会阻止服务启动，搜索接口会自动回退 MySQL。
func Init(ctx context.Context) {
	dir := indexDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		indexErr = fmt.Errorf("create search index dir: %w", err)
		g.Log().Warningf(ctx, "[Search] 初始化跳过: %v", indexErr)
		return
	}
	path := filepath.Join(dir, "videos.bleve")
	idx, err := openIndex(path)
	mu.Lock()
	index, indexErr = idx, err
	mu.Unlock()
	if err != nil {
		g.Log().Warningf(ctx, "[Search] 内置索引打开失败，搜索回退 MySQL: %v", err)
		return
	}
	loadState()
	g.Log().Infof(ctx, "[Search] 内置索引已就绪: %s", path)

	// 启动后异步全量/增量同步，避免阻塞服务启动。
	go func() {
		if err := SyncAll(context.Background()); err != nil {
			g.Log().Warningf(ctx, "[Search] 首次同步失败: %v", err)
		}
	}()
	go syncLoop(context.Background())
}

func indexDir() string {
	if env := strings.TrimSpace(os.Getenv("MACCMS_SEARCH_INDEX")); env != "" {
		return env
	}
	return filepath.Join(utils.GetExecDir(), "runtime", "search")
}

func statePath() string {
	return filepath.Join(indexDir(), "sync_state.json")
}

func openIndex(path string) (bleve.Index, error) {
	if idx, err := bleve.Open(path); err == nil {
		return idx, nil
	}
	return bleve.New(path, newVodMapping())
}

func newVodMapping() mapping.IndexMapping {
	im := bleve.NewIndexMapping()
	im.DefaultAnalyzer = analyzerName
	im.DefaultField = "text"
	im.StoreDynamic = false
	im.IndexDynamic = false
	im.DocValuesDynamic = false

	vod := bleve.NewDocumentMapping()

	searchable := bleve.NewTextFieldMapping()
	searchable.Analyzer = analyzerName
	searchable.Store = true
	searchable.Index = true
	searchable.IncludeTermVectors = true
	searchable.IncludeInAll = false
	for _, f := range []string{"vod_name", "vod_sub", "series_name"} {
		vod.AddFieldMappingsAt(f, searchable)
	}

	keywordField := bleve.NewTextFieldMapping()
	keywordField.Analyzer = "keyword"
	keywordField.Store = true
	keywordField.Index = true
	keywordField.IncludeInAll = false
	for _, f := range []string{"vod_en", "vod_letter", "vod_name_raw"} {
		vod.AddFieldMappingsAt(f, keywordField)
	}

	storedOnly := bleve.NewTextFieldMapping()
	storedOnly.Store = true
	storedOnly.Index = false
	storedOnly.IncludeInAll = false
	for _, f := range []string{"vod_pic", "vod_remarks"} {
		vod.AddFieldMappingsAt(f, storedOnly)
	}

	numberField := bleve.NewNumericFieldMapping()
	numberField.Store = true
	numberField.Index = true
	numberField.DocValues = true
	numberField.IncludeInAll = false
	for _, f := range []string{
		"vod_id", "vod_level", "vod_time", "vod_hits", "vod_score",
		"vod_status", "type_id", "type_id_1", "season_num",
	} {
		vod.AddFieldMappingsAt(f, numberField)
	}

	im.AddDocumentMapping("vod", vod)
	return im
}

// Ready 表示索引是否已经打开并通过首次同步。
func Ready() bool {
	mu.RLock()
	ready := index != nil && indexErr == nil
	mu.RUnlock()
	if !ready {
		return false
	}
	if state.LastSyncAt > 0 {
		return true
	}
	n, err := DocCount()
	return err == nil && n > 0
}

func DocCount() (uint64, error) {
	mu.RLock()
	idx := index
	mu.RUnlock()
	if idx == nil {
		return 0, fmt.Errorf("search index not initialized")
	}
	return idx.DocCount()
}

func loadState() {
	b, err := os.ReadFile(statePath())
	if err != nil {
		return
	}
	var st syncState
	if err := json.Unmarshal(b, &st); err == nil {
		state = st
	}
}

func saveState() {
	b, err := json.Marshal(state)
	if err != nil {
		return
	}
	_ = os.WriteFile(statePath(), b, 0644)
}

func syncLoop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := SyncIncremental(); err != nil {
				g.Log().Warningf(ctx, "[Search] 增量同步失败: %v", err)
			}
		}
	}
}

// SyncAll 重建/补齐索引：分批读取 vod 表并写入 Bleve。
func SyncAll(ctx ...context.Context) error {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return fmt.Errorf("database unavailable: %v", err)
	}
	idx, err := currentIndex()
	if err != nil {
		return err
	}

	prefix := config.GetInstance().Database.Prefix
	table := prefix + "vod"

	var maxTime int64
	var seen int64
	batchErr := error(nil)
	db.Model(table).Fields(strings.Join(VodFields, ",")).
		Where("vod_status", 1).
		Chunk(500, func(records gdb.Result, err error) bool {
			if err != nil {
				batchErr = err
				return false
			}
			if len(records) == 0 {
				return true
			}
			batch := idx.NewBatch()
			for _, rec := range records {
				doc := docFromRecord(rec)
				id := gconv.String(doc["vod_id"])
				if id == "" || id == "0" {
					continue
				}
				_ = batch.Index(id, doc)
				if t := gconv.Int64(rec["vod_time"]); t > maxTime {
					maxTime = t
				}
			}
			if err := idx.Batch(batch); err != nil {
				batchErr = err
				return false
			}
			seen += int64(len(records))
			return true
		})
	if batchErr != nil {
		return batchErr
	}

	state.LastVodTime = maxTime
	state.LastSyncAt = time.Now().Unix()
	saveState()
	g.Log().Infof(context.Background(), "[Search] 全量同步完成，索引文档数: %d", seen)
	return nil
}

// SyncIncremental 按 vod_time 增量同步，覆盖后台导入/采集等未显式挂钩的变更。
func SyncIncremental() error {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return fmt.Errorf("database unavailable: %v", err)
	}
	idx, err := currentIndex()
	if err != nil {
		return err
	}

	prefix := config.GetInstance().Database.Prefix
	m := db.Model(prefix+"vod").Fields(strings.Join(VodFields, ",")).Where("vod_status", 1)
	since := state.LastVodTime
	if since > 0 {
		m = m.WhereGTE("vod_time", since-2)
	}
	var maxTime = since
	batchErr := error(nil)
	m.Chunk(500, func(records gdb.Result, err error) bool {
		if err != nil {
			batchErr = err
			return false
		}
		if len(records) == 0 {
			return true
		}
		batch := idx.NewBatch()
		for _, rec := range records {
			doc := docFromRecord(rec)
			id := gconv.String(doc["vod_id"])
			if id == "" || id == "0" {
				continue
			}
			_ = batch.Index(id, doc)
			if t := gconv.Int64(rec["vod_time"]); t > maxTime {
				maxTime = t
			}
		}
		if err := idx.Batch(batch); err != nil {
			batchErr = err
			return false
		}
		return true
	})
	if batchErr != nil {
		return batchErr
	}
	state.LastVodTime = maxTime
	state.LastSyncAt = time.Now().Unix()
	saveState()
	return nil
}

// SyncOne 同步单条视频；数据库不存在时删除索引文档。
func SyncOne(vodID int64) error {
	if vodID <= 0 {
		return nil
	}
	idx, err := currentIndex()
	if err != nil {
		return err
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		return fmt.Errorf("database unavailable: %v", err)
	}
	prefix := config.GetInstance().Database.Prefix
	rec, err := db.Model(prefix+"vod").
		Fields(strings.Join(VodFields, ",")).
		Where("vod_id", vodID).One()
	if err != nil || rec == nil {
		return idx.Delete(strconv.FormatInt(vodID, 10))
	}
	if rec["vod_status"].Int() != 1 {
		return idx.Delete(strconv.FormatInt(vodID, 10))
	}
	return idx.Index(strconv.FormatInt(vodID, 10), docFromRecord(rec))
}

// SyncMany 同步多条视频。
func SyncMany(ids []int64) {
	for _, id := range ids {
		_ = SyncOne(id)
	}
}

// Delete 从索引删除指定视频。
func Delete(vodID int64) {
	idx, err := currentIndex()
	if err != nil || vodID <= 0 {
		return
	}
	_ = idx.Delete(strconv.FormatInt(vodID, 10))
}

func currentIndex() (bleve.Index, error) {
	mu.RLock()
	idx, err := index, indexErr
	mu.RUnlock()
	if err != nil {
		return nil, err
	}
	if idx == nil {
		return nil, fmt.Errorf("search index not initialized")
	}
	return idx, nil
}

func docFromRecord(rec gdb.Record) map[string]interface{} {
	doc := make(map[string]interface{}, len(VodFields)+1)
	for _, field := range VodFields {
		switch field {
		case "vod_id", "vod_level", "vod_time", "vod_hits", "vod_score",
			"vod_status", "type_id", "type_id_1", "season_num":
			doc[field] = gconv.Int64(rec[field])
		default:
			doc[field] = rec[field].String()
		}
	}
	name := gconv.String(doc["vod_name"])
	doc["vod_name_raw"] = strings.ToLower(name)
	series := strings.TrimSpace(gconv.String(doc["series_name"]))
	seasonNum := gconv.Int(doc["season_num"])
	if series == "" || seasonNum <= 0 {
		parsedSeries, parsedSeason := season.Parse(name)
		if series == "" {
			series = parsedSeries
		}
		if seasonNum <= 0 {
			seasonNum = parsedSeason
		}
	}
	doc["series_name"] = series
	doc["season_num"] = seasonNum
	doc["vod_en"] = strings.ToUpper(strings.TrimSpace(gconv.String(doc["vod_en"])))
	doc["vod_letter"] = strings.ToUpper(strings.TrimSpace(gconv.String(doc["vod_letter"])))
	if gconv.Int64(doc["vod_id"]) <= 0 {
		doc["vod_id"] = gconv.Int64(rec["vod_id"])
	}
	return doc
}

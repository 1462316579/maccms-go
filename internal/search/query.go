package search

import (
	"strings"

	"github.com/blevesearch/bleve/v2"
	bs "github.com/blevesearch/bleve/v2/search"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"
)

// Result 是一次 Bleve 搜索的标准化结果。
type Result struct {
	List  []g.Map
	Total int
}

// VodSearch 使用内置 Bleve 索引搜索视频，并按季名、季号、点击量排序。
func VodSearch(keyword string, page, limit int) (Result, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" || page < 1 || limit < 1 {
		return Result{List: []g.Map{}}, nil
	}
	idx, err := currentIndex()
	if err != nil {
		return Result{List: []g.Map{}}, err
	}

	q := bleve.NewBooleanQuery()

	nameQ := bleve.NewMatchQuery(keyword)
	nameQ.SetField("vod_name")
	q.AddShould(nameQ)

	seriesQ := bleve.NewMatchQuery(keyword)
	seriesQ.SetField("series_name")
	q.AddShould(seriesQ)

	subQ := bleve.NewMatchQuery(keyword)
	subQ.SetField("vod_sub")
	q.AddShould(subQ)

	lower := strings.ToLower(keyword)
	rawQ := bleve.NewWildcardQuery("*" + lower + "*")
	rawQ.SetField("vod_name_raw")
	q.AddShould(rawQ)

	upper := strings.ToUpper(keyword)
	if isASCIILetters(keyword) {
		for _, field := range []string{"vod_en", "vod_letter"} {
			prefixQ := bleve.NewWildcardQuery(upper + "*")
			prefixQ.SetField(field)
			q.AddShould(prefixQ)
		}
	}

	one := float64(1)
	statusQ := bleve.NewNumericRangeInclusiveQuery(&one, &one, boolPtr(true), boolPtr(true))
	statusQ.SetField("vod_status")
	q.AddMust(statusQ)

	req := bleve.NewSearchRequestOptions(q, limit, (page-1)*limit, false)
	req.Fields = VodFields
	req.SortByCustom(bs.SortOrder{
		&bs.SortField{Field: "series_name", Desc: false, Type: bs.SortFieldAuto, Missing: bs.SortFieldMissingFirst},
		&bs.SortField{Field: "season_num", Desc: false, Type: bs.SortFieldAsNumber, Missing: bs.SortFieldMissingFirst},
		&bs.SortField{Field: "vod_hits", Desc: true, Type: bs.SortFieldAsNumber, Missing: bs.SortFieldMissingLast},
		&bs.SortField{Field: "vod_id", Desc: false, Type: bs.SortFieldAsNumber, Missing: bs.SortFieldMissingLast},
	})

	res, err := idx.Search(req)
	if err != nil {
		return Result{List: []g.Map{}}, err
	}

	list := make([]g.Map, 0, len(res.Hits))
	for _, hit := range res.Hits {
		item := g.Map{}
		for _, field := range VodFields {
			if v, ok := hit.Fields[field]; ok {
				item[field] = normalizeField(field, v)
			}
		}
		list = append(list, item)
	}
	return Result{List: list, Total: int(res.Total)}, nil
}

func normalizeField(field string, v interface{}) interface{} {
	switch field {
	case "vod_id", "vod_level", "vod_time", "vod_hits", "vod_score",
		"vod_status", "type_id", "type_id_1", "season_num":
		return gconv.Int64(v)
	default:
		return gconv.String(v)
	}
}

func isASCIILetters(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			continue
		}
		return false
	}
	return true
}

func boolPtr(v bool) *bool { return &v }

package controller

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

type MallGoodsController struct{}

func NewMallGoodsController() *MallGoodsController {
	return &MallGoodsController{}
}

func (c *MallGoodsController) Index(r *ghttp.Request) {
	page := r.Get("page").Int()
	limit := r.Get("limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	typ := r.Get("type").String()
	status := r.Get("status").String()
	wd := r.Get("wd").String()

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "mall_goods"
		model := db.Model(tableName)

		if typ != "" {
			model = model.Where("mall_goods_type", typ)
		}
		if status != "" {
			model = model.Where("mall_goods_status", status)
		}
		if wd != "" {
			model = model.WhereLike("mall_goods_name", "%"+wd+"%")
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("mall_goods_id").Limit(limit).Offset(offset).All()

		for _, record := range records {
			t := record["mall_goods_time"].Int64()
			timeStr := ""
			if t > 0 {
				timeStr = time.Unix(t, 0).Format("2006-01-02 15:04")
			}
			extArr := g.Map{}
			if ext := record["mall_goods_ext"].String(); ext != "" {
				_ = json.Unmarshal([]byte(ext), &extArr)
			}
			price := ""
			if v, ok := extArr["price"]; ok {
				price = strings.TrimSpace(mallExtString(v))
			}
			list = append(list, g.Map{
				"mall_goods_id":     record["mall_goods_id"].String(),
				"mall_goods_name":   record["mall_goods_name"].String(),
				"mall_goods_type":   record["mall_goods_type"].String(),
				"mall_goods_points": record["mall_goods_points"].String(),
				"mall_goods_stock":  record["mall_goods_stock"].String(),
				"mall_goods_sort":   record["mall_goods_sort"].String(),
				"mall_goods_status": record["mall_goods_status"].String(),
				"mall_goods_time":   timeStr,
				"mall_goods_price":  price,
			})
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	params := url.Values{}
	params.Set("page", "{page}")
	params.Set("limit", "{limit}")
	for k, v := range map[string]string{"type": typ, "status": status, "wd": wd} {
		if v != "" {
			params.Set(k, v)
		}
	}
	curURL := config.GetInstance().GetAdminPath() + "/mall_goods/index?" + params.Encode()

	RenderAdminTpl(r, "admin/mall_goods/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
		"param":   r.GetMap(),
	})
}

func mallExtString(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%.0f", t)
		}
		return fmt.Sprintf("%v", t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

func (c *MallGoodsController) Info(r *ghttp.Request) {
	id := r.Get("mall_goods_id").Int()
	info := g.Map{}

	if r.Method == "POST" {
		c.save(r)
		return
	}

	if id > 0 {
		db, err := service.GetDB()
		if err == nil && db != nil {
			cfg := config.GetInstance()
			record, _ := db.Model(cfg.Database.Prefix+"mall_goods").Where("mall_goods_id", id).One()
			if record != nil {
				extArr := g.Map{}
				if ext := record["mall_goods_ext"].String(); ext != "" {
					json.Unmarshal([]byte(ext), &extArr)
				}
				info = g.Map{
					"mall_goods_id":      record["mall_goods_id"].String(),
					"mall_goods_name":    record["mall_goods_name"].String(),
					"mall_goods_type":    record["mall_goods_type"].String(),
					"mall_goods_points":  record["mall_goods_points"].String(),
					"mall_goods_stock":   record["mall_goods_stock"].String(),
					"mall_goods_sort":    record["mall_goods_sort"].String(),
					"mall_goods_status":  record["mall_goods_status"].String(),
					"mall_goods_ext_arr": extArr,
				}
			}
		}
	} else {
		info = g.Map{
			"mall_goods_type":    "points",
			"mall_goods_status":  "1",
			"mall_goods_ext_arr": g.Map{},
		}
	}

	groupList := []interface{}{}
	if db, err := service.GetDB(); err == nil && db != nil {
		cfg := config.GetInstance()
		records, _ := db.Model(cfg.Database.Prefix + "group").OrderAsc("group_id").All()
		for _, v := range records {
			groupList = append(groupList, g.Map{
				"group_id":   v["group_id"].String(),
				"group_name": v["group_name"].String(),
			})
		}
	}

	RenderAdminTpl(r, "admin/mall_goods/info.html", g.Map{
		"info":       info,
		"group_list": groupList,
	})
}

func (c *MallGoodsController) save(r *ghttp.Request) {
	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "mall_goods"

	id := r.Get("mall_goods_id").Int()
	typ := r.Get("mall_goods_type").String()

	ext := g.Map{}
	// 通用价格字段（金额）
	price := strings.TrimSpace(r.Get("price").String())
	if price == "" {
		price = "0"
	}
	pointsPrice := r.Get("mall_goods_points").Int()
	switch typ {
	case "vip":
		ext["price"] = price
		ext["group_id"] = r.Get("vip_group_id").Int()
		ext["days"] = r.Get("vip_days").Int()
		pointsPrice = 0 // VIP套餐不显示/不使用积分价格
	case "points":
		ext["price"] = "0"
		ext["group_id"] = r.Get("vip_group_id").Int()
		ext["days"] = r.Get("vip_days").Int()
		// 积分套餐可额外发放积分（复用 points 字段可选）
		if add := r.Get("add_points").Int(); add > 0 {
			ext["add_points"] = add
		}
	case "money":
		// 兼容旧类型：普通金额商品
		ext["price"] = price
	default:
		// 兼容旧类型，按普通商品处理
		ext["price"] = price
	}
	extJSON, _ := json.Marshal(ext)

	data := g.Map{
		"mall_goods_name":   strings.TrimSpace(r.Get("mall_goods_name").String()),
		"mall_goods_type":   typ,
		"mall_goods_points": pointsPrice,
		"mall_goods_stock":  0,
		"mall_goods_sort":   r.Get("mall_goods_sort").Int(),
		"mall_goods_status": r.Get("mall_goods_status").Int(),
		"mall_goods_ext":    string(extJSON),
	}
	if data["mall_goods_name"].(string) == "" {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "名称不能为空"})
		return
	}

	var err2 error
	if id > 0 {
		_, err2 = db.Model(tableName).Where("mall_goods_id", id).Data(data).Update()
	} else {
		data["mall_goods_time"] = time.Now().Unix()
		_, err2 = db.Model(tableName).Data(data).Insert()
	}
	if err2 != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err2.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功", "url": config.GetInstance().GetAdminPath() + "/mall_goods/index"})
}

func (c *MallGoodsController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	all := r.Get("all").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "mall_goods"

	if all == 1 {
		_, err = db.Model(tableName).WhereGT("mall_goods_id", 0).Delete()
	} else if len(ids) > 0 {
		_, err = db.Model(tableName).WhereIn("mall_goods_id", ids).Delete()
	} else {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "删除失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "删除成功"})
}

// Field 切换启用状态
func (c *MallGoodsController) Field(r *ghttp.Request) {
	id := r.Get("id").Int()
	val := r.Get("val").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	_, err = db.Model(cfg.Database.Prefix+"mall_goods").Where("mall_goods_id", id).Data(g.Map{"mall_goods_status": val}).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "操作失败"})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "操作成功"})
}

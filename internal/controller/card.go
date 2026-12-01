package controller

import (
	"math/rand"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
	"maccms-go/internal/utils"
)

type CardController struct{}

func NewCardController() *CardController {
	return &CardController{}
}

func (c *CardController) Index(r *ghttp.Request) {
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

	saleStatus := r.Get("sale_status").String()
	useStatus := r.Get("use_status").String()
	wd := r.Get("wd").String()
	t := r.Get("time").String()
	export := r.Get("export").String()

	var list []interface{}
	total := 0

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err == nil && db != nil {
		tableName := cfg.Database.Prefix + "card"
		model := db.Model(tableName)

		if saleStatus == "0" || saleStatus == "1" {
			model = model.Where("card_sale_status", saleStatus)
		}
		if useStatus == "0" || useStatus == "1" {
			model = model.Where("card_use_status", useStatus)
		}
		if wd != "" {
			model = model.WhereLike("card_no", "%"+wd+"%")
		}
		if t != "" {
			var threshold int64
			if t == "1" {
				db.Model(tableName).Fields("max(card_add_time)").Scan(&threshold)
			} else {
				days := 0
				switch t {
				case "0":
					days = 0
				case "7":
					days = 7
				case "30":
					days = 30
				}
				threshold = time.Now().AddDate(0, 0, -days).Unix()
			}
			model = model.WhereGTE("card_add_time", threshold)
		}

		if export == "1" {
			records, _ := model.OrderDesc("card_id").Limit(9999).All()
			var sb strings.Builder
			sb.WriteString("卡号,密码,充值时间\n")
			for _, rec := range records {
				ct := rec["card_add_time"].Int64()
				sb.WriteString("=\"" + rec["card_no"].String() + "\",=\"" + rec["card_pwd"].String() + "\"," + time.Unix(ct, 0).Format("2006-01-02 15:04:05") + "\n")
			}
			r.Response.Header().Set("Content-Type", "text/csv")
			r.Response.Header().Set("Content-Disposition", "attachment;filename=card_"+time.Now().Format("2006-01-02")+".csv")
			r.Response.Write([]byte(sb.String()))
			return
		}

		total, _ = model.Count()
		offset := (page - 1) * limit
		records, _ := model.OrderDesc("card_id").Limit(limit).Offset(offset).All()

		userTable := cfg.Database.Prefix + "user"
		for _, record := range records {
			item := g.Map{
				"card_id":          record["card_id"].String(),
				"card_no":          record["card_no"].String(),
				"card_pwd":         record["card_pwd"].String(),
				"card_money":       record["card_money"].String(),
				"card_points":      record["card_points"].String(),
				"card_add_time":    record["card_add_time"].String(),
				"card_use_time":    record["card_use_time"].String(),
				"card_sale_status": record["card_sale_status"].String(),
				"card_use_status":  record["card_use_status"].String(),
				"user_id":          record["user_id"].String(),
			}
			uid := record["user_id"].Int()
			if uid > 0 {
				user, _ := db.Model(userTable).Where("user_id", uid).One()
				if user != nil {
					item["user"] = g.Map{"user_name": user["user_name"].String()}
				}
			}
			list = append(list, item)
		}
	}

	if list == nil {
		list = []interface{}{}
	}

	params := url.Values{}
	params.Set("page", "{page}")
	params.Set("limit", "{limit}")
	if saleStatus != "" {
		params.Set("sale_status", saleStatus)
	}
	if useStatus != "" {
		params.Set("use_status", useStatus)
	}
	if wd != "" {
		params.Set("wd", wd)
	}
	if t != "" {
		params.Set("time", t)
	}
	curURL := config.GetInstance().GetAdminPath() + "/card/index?" + params.Encode()

	RenderAdminTpl(r, "admin/card/index.html", g.Map{
		"list":    list,
		"total":   total,
		"page":    page,
		"limit":   limit,
		"cur_url": curURL,
	})
}

func (c *CardController) Info(r *ghttp.Request) {
	info := g.Map{}
	RenderAdminTpl(r, "admin/card/info.html", g.Map{
		"info": info,
	})
}

func (c *CardController) Save(r *ghttp.Request) {
	num := r.Get("num").Int()
	money := r.Get("money").Int()
	point := r.Get("point").Int()
	roleNo := r.Get("role_no").String()
	rolePwd := r.Get("role_pwd").String()

	if num <= 0 || money <= 0 || point <= 0 {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "参数错误"})
		return
	}

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}

	tableName := cfg.Database.Prefix + "card"
	now := time.Now().Unix()
	var rows []g.Map
	for i := 0; i < num; i++ {
		cardNo := genCardStr(16, roleNo)
		cardPwd := genCardStr(8, rolePwd)
		rows = append(rows, g.Map{
			"card_no":          cardNo,
			"card_pwd":         cardPwd,
			"card_money":       money,
			"card_points":      point,
			"card_add_time":    now,
			"card_sale_status": 0,
			"card_use_status":  0,
		})
	}
	_, err = db.Model(tableName).Data(rows).Insert()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "保存失败: " + err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 1, "msg": "保存成功"})
}

func (c *CardController) Del(r *ghttp.Request) {
	ids := r.Get("ids").Strings()
	all := r.Get("all").Int()

	cfg := config.GetInstance()
	db, err := service.GetDB()
	if err != nil || db == nil {
		r.Response.WriteJson(g.Map{"code": 0, "msg": "数据库连接失败"})
		return
	}
	tableName := cfg.Database.Prefix + "card"

	if all == 1 {
		_, err = db.Model(tableName).WhereGT("card_id", 0).Delete()
	} else if len(ids) > 0 {
		_, err = db.Model(tableName).WhereIn("card_id", ids).Delete()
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

// genCardStr 按规则生成随机字符串：letter=纯字母, num=纯数字, 其它=混合
func genCardStr(length int, rule string) string {
	switch rule {
	case "num":
		return utils.GenRandomNumbers(length)
	case "letter":
		const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
		b := make([]byte, length)
		for i := range b {
			b[i] = chars[rand.Intn(len(chars))]
		}
		return string(b)
	default:
		return utils.GenRandomString(length)
	}
}

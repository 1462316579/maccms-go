package controller

import (
	"bytes"
	"context"
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

// PaymentController implements the APP payment endpoints and public gateway callbacks.
type PaymentController struct{}

func NewPaymentController() *PaymentController { return &PaymentController{} }

func writePaymentJSON(r *ghttp.Request, code int, msg string, data interface{}) {
	r.Response.WriteJson(g.Map{"code": code, "msg": msg, "data": data})
}

func paymentPayMap() map[string]interface{} {
	cfg := loadMaccmsConfig()
	if cfg == nil {
		return map[string]interface{}{}
	}
	pay, ok := cfg["pay"].(map[string]interface{})
	if !ok || pay == nil {
		return map[string]interface{}{}
	}
	return pay
}

func paymentChannelMap(pay map[string]interface{}, channel string) map[string]string {
	out := map[string]string{}
	sub, ok := pay[channel].(map[string]interface{})
	if !ok || sub == nil {
		return out
	}
	for k, v := range sub {
		out[k] = strings.TrimSpace(gconv.String(v))
	}
	return out
}

var paymentChannels = []struct {
	Type    string
	Name    string
	Keys    []string
	PayType []string
}{
	{"alipay", "支付宝", []string{"appid", "account", "appkey"}, nil},
	{"alipay_f2f", "支付宝当面付", []string{"appid", "app_private_key", "alipay_public_key"}, nil},
	{"weixin", "微信支付", []string{"appid", "mchid", "appkey"}, nil},
	{"epay", "易支付", []string{"api_url", "appid", "appkey"}, []string{"alipay", "wxpay", "qqpay"}},
	{"codepay", "码支付", []string{"appid", "appkey"}, []string{"alipay", "wxpay", "qqpay"}},
	{"zhapay", "幻兮支付", []string{"appid", "appkey"}, []string{"wxpay", "alipay"}},
	{"jeepay", "JeePay", []string{"api_url", "mch_no", "appid", "appkey"}, nil},
	{"card", "卡密支付", []string{"url"}, nil},
}

func paymentChannelReady(channel string, m map[string]string) bool {
	if channel == "card" {
		return m["url"] != ""
	}
	if channel == "alipay_f2f" {
		return m["appid"] != "" && m["app_private_key"] != "" && m["alipay_public_key"] != ""
	}
	for _, c := range paymentChannels {
		if c.Type != channel {
			continue
		}
		for _, key := range c.Keys {
			if m[key] == "" {
				return false
			}
		}
		return true
	}
	return false
}

func paymentEnabled(pay map[string]interface{}) bool {
	if pay == nil {
		return false
	}
	open := strings.TrimSpace(gconv.String(pay["open"]))
	return open == "" || open == "1"
}

func paymentDefaultChannel(pay map[string]interface{}) string {
	for _, c := range paymentChannels {
		if c.Type == "card" {
			continue
		}
		if paymentChannelReady(c.Type, paymentChannelMap(pay, c.Type)) {
			return c.Type
		}
	}
	return ""
}

func paymentMD5(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func paymentSortedSign(params map[string]string, secret string, skipSignType bool) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || (skipSignType && k == "sign_type") || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, k+"="+params[k])
	}
	return paymentMD5(strings.Join(pairs, "&") + secret)
}

func paymentWeixinSign(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	return strings.ToUpper(paymentMD5(strings.Join(parts, "&") + "&key=" + secret))
}

func paymentJeepaySign(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || strings.TrimSpace(v) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return strings.ToLower(keys[i]) < strings.ToLower(keys[j])
	})
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	return strings.ToUpper(paymentMD5(strings.Join(parts, "&") + "&key=" + secret))
}

func paymentSignEqual(expected, actual string) bool {
	if expected == "" || actual == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(expected)), []byte(strings.ToLower(actual))) == 1
}

func paymentVerifyAlipayF2F(params map[string]string, publicKeyText string) bool {
	block, _ := pem.Decode([]byte(publicKeyText))
	if block == nil {
		block = &pem.Block{Type: "PUBLIC KEY", Bytes: []byte{}}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKeyText))
		if err != nil {
			return false
		}
		block.Bytes = decoded
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return false
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return false
	}
	signature, err := base64.StdEncoding.DecodeString(params["sign"])
	if err != nil {
		return false
	}
	keys := make([]string, 0, len(params))
	for key, value := range params {
		if key != "sign" && key != "sign_type" && value != "" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, key+"="+params[key])
	}
	hash := sha256.Sum256([]byte(strings.Join(pairs, "&")))
	return rsa.VerifyPKCS1v15(key, crypto.SHA256, hash[:], signature) == nil
}

func paymentBuildSignedURL(base string, params map[string]string, secret string, skipSignType bool) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	signParts := make([]string, 0, len(keys))
	urlParts := make([]string, 0, len(keys)+1)
	for _, k := range keys {
		signParts = append(signParts, k+"="+params[k])
		urlParts = append(urlParts, url.QueryEscape(k)+"="+url.QueryEscape(params[k]))
	}
	sign := paymentMD5(strings.Join(signParts, "&") + secret)
	urlParts = append(urlParts, "sign="+sign)
	if !skipSignType {
		urlParts = append(urlParts, "sign_type=MD5")
	}
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + strings.Join(urlParts, "&")
}

// paymentRequestParams 读取 GET/POST/JSON/XML 回调参数。
func paymentRequestParams(r *ghttp.Request) map[string]string {
	params := map[string]string{}
	for k, v := range r.GetMap() {
		params[k] = gconv.String(v)
	}
	body, _ := io.ReadAll(r.Request.Body)
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return params
	}
	if json.Valid(body) {
		var raw map[string]interface{}
		if json.Unmarshal(body, &raw) == nil {
			for k, v := range raw {
				params[k] = gconv.String(v)
			}
		}
		return params
	}
	if strings.HasPrefix(trimmed, "<xml") {
		var raw map[string]string
		if err := xml.Unmarshal(body, &raw); err == nil {
			for k, v := range raw {
				params[k] = v
			}
		}
	}
	return params
}

// 路由参数不能参与网关验签；PHP 版同样在验签前清掉这些字段。
func paymentCleanCallbackParams(params map[string]string) map[string]string {
	for _, key := range []string{
		"pay_type", "payType", "s", "callback_route",
		"/payment/notify/pay_type/epay", "/payment/notify/pay_type/codepay",
		"/payment/notify/pay_type/zhapay", "/payment/notify/pay_type/alipay",
		"/payment/notify/pay_type/weixin", "/payment/notify/pay_type/jeepay",
	} {
		delete(params, key)
	}
	return params
}

// PaymentConfig GET /api/v1/payment/config
func (c *PaymentController) PaymentConfig(r *ghttp.Request) {
	pay := paymentPayMap()
	min := gconv.Float64(pay["min"])
	scale := gconv.Float64(pay["scale"])
	if scale <= 0 {
		scale = 1
	}
	methods := make([]g.Map, 0, len(paymentChannels))
	for _, ch := range paymentChannels {
		channelCfg := paymentChannelMap(pay, ch.Type)
		ready := paymentEnabled(pay) && paymentChannelReady(ch.Type, channelCfg)
		if !ready {
			continue
		}
		item := g.Map{"type": ch.Type, "name": ch.Name, "ready": true}
		if len(ch.PayType) > 0 {
			ways := make([]g.Map, 0, len(ch.PayType))
			for _, pt := range ch.PayType {
				label := pt
				switch pt {
				case "alipay":
					label = "支付宝"
				case "wxpay":
					label = "微信支付"
				case "qqpay":
					label = "QQ钱包"
				}
				ways = append(ways, g.Map{"type": pt, "name": label})
			}
			item["paytypes"] = ways
		}
		methods = append(methods, item)
	}

	userPoints := 0
	if uid := appUserID(r); uid > 0 {
		if db, err := service.GetDB(); err == nil && db != nil {
			cfg := config.GetInstance()
			user, _ := db.Model(cfg.Database.Prefix+"user").Where("user_id", uid).One()
			if user != nil {
				userPoints = gconv.Int(user["user_points"])
			}
		}
	}
	writePaymentJSON(r, 1, "success", g.Map{
		"min":         min,
		"scale":       scale,
		"methods":     methods,
		"card_url":    paymentChannelMap(pay, "card")["url"],
		"user_points": userPoints,
	})
}

// CreatePaymentOrder POST /api/v1/payment/create
func (c *PaymentController) CreatePaymentOrder(r *ghttp.Request) {
	uid := appUserID(r)
	if uid <= 0 {
		writePaymentJSON(r, 1001, "请先登录", nil)
		return
	}
	pay := paymentPayMap()
	min := gconv.Float64(pay["min"])
	scale := gconv.Float64(pay["scale"])
	if scale <= 0 {
		scale = 1
	}
	price := gconv.Float64(r.Get("price").String())
	if price <= 0 {
		price = gconv.Float64(r.Get("amount").String())
	}
	if price <= 0 {
		writePaymentJSON(r, 1002, "充值金额必须大于 0", nil)
		return
	}
	if min > 0 && price < min {
		writePaymentJSON(r, 1002, fmt.Sprintf("最低充值金额为 %.2f 元", min), nil)
		return
	}
	if !paymentEnabled(pay) {
		writePaymentJSON(r, 1002, "支付功能未开启", nil)
		return
	}
	payType := strings.TrimSpace(r.Get("pay_type").String())
	if payType == "" {
		payType = paymentDefaultChannel(pay)
	}
	points := int(math.Floor(price*scale + 0.5))
	if points <= 0 {
		points = 1
	}

	db, err := service.GetDB()
	if err != nil || db == nil {
		writePaymentJSON(r, 5003, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	now := time.Now().Unix()
	orderCode := fmt.Sprintf("PAY%d%04d", now, time.Now().Nanosecond()/100000)
	_, err = db.Model(cfg.Database.Prefix + "order").Data(g.Map{
		"user_id":        uid,
		"order_code":     orderCode,
		"order_price":    price,
		"order_time":     now,
		"order_points":   points,
		"order_pay_type": payType,
		"order_pay_time": 0,
		"order_status":   0,
		"order_remarks":  `{"biz":"points_recharge","client":"app"}`,
	}).Insert()
	if err != nil {
		writePaymentJSON(r, 1003, "创建订单失败: "+err.Error(), nil)
		return
	}
	writePaymentJSON(r, 1, "success", g.Map{
		"order_id":     orderCode,
		"order_code":   orderCode,
		"order_price":  price,
		"order_points": points,
		"order_time":   now,
		"pay_type":     payType,
	})
}

func paymentOrderByCode(r *ghttp.Request, orderCode string, requireUser bool) (g.Map, error) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return nil, fmt.Errorf("数据库连接失败")
	}
	cfg := config.GetInstance()
	model := db.Model(cfg.Database.Prefix+"order").Where("order_code", orderCode)
	if requireUser {
		uid := appUserID(r)
		if uid <= 0 {
			return nil, fmt.Errorf("请先登录")
		}
		model = model.Where("user_id", uid)
	}
	record, err := model.One()
	if err != nil || record == nil || record.IsEmpty() {
		return nil, fmt.Errorf("订单不存在")
	}
	return g.Map{
		"order_id":       record["order_id"].Int(),
		"order_code":     record["order_code"].String(),
		"user_id":        record["user_id"].Int(),
		"order_price":    gconv.Float64(record["order_price"]),
		"order_points":   gconv.Int(record["order_points"]),
		"order_pay_type": record["order_pay_type"].String(),
		"order_pay_time": gconv.Int64(record["order_pay_time"]),
		"order_status":   gconv.Int(record["order_status"]),
		"order_remarks":  record["order_remarks"].String(),
		"order_time":     gconv.Int64(record["order_time"]),
	}, nil
}

func paymentNotifyURL(payType string) string {
	base := ""
	cfg := loadMaccmsConfig()
	if cfg != nil {
		if pay, ok := cfg["pay"].(map[string]interface{}); ok {
			for _, key := range []string{"notify_url", "callback_url", "domain"} {
				if value := strings.TrimSpace(gconv.String(pay[key])); value != "" {
					base = value
					break
				}
			}
		}
	}
	if base == "" && cfg != nil {
		if site, ok := cfg["site"].(map[string]interface{}); ok {
			for _, key := range []string{"site_url", "site_domain", "web_url"} {
				if value := strings.TrimSpace(gconv.String(site[key])); value != "" {
					base = value
					break
				}
			}
		}
	}
	if base == "" {
		if cfg != nil {
			base = strings.TrimSpace(gconv.String(cfg["site_url"]))
		}
	}
	// no hardcoded fallback; configure site_url in backend settings
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	return strings.TrimRight(base, "/") + "/payment/notify/" + payType
}

func paymentGatewayParams(payType string, pay map[string]interface{}, r *ghttp.Request, order g.Map) (g.Map, error) {
	channel := paymentChannelMap(pay, payType)
	code := gconv.String(order["order_code"])
	price := gconv.Float64(order["order_price"])
	notifyURL := paymentNotifyURL(payType)
	clientIP := r.GetClientIp()

	switch payType {
	case "epay":
		payway := strings.TrimSpace(r.Get("paytype").String())
		data := map[string]string{
			"pid":          channel["appid"],
			"notify_url":   notifyURL,
			"return_url":   notifyURL,
			"out_trade_no": code,
			"name":         "积分充值（UID：" + gconv.String(order["user_id"]) + "）",
			"money":        strconv.FormatFloat(price, 'f', 2, 64),
		}
		switch payway {
		case "alipay":
			data["type"] = "1"
		case "wxpay", "weixin":
			data["type"] = "3"
		case "qqpay":
			data["type"] = "2"
		}
		base := strings.TrimRight(channel["api_url"], "/")
		if base == "" {
			return nil, fmt.Errorf("易支付接口地址未配置")
		}
		return g.Map{"type": "url", "pay_url": paymentBuildSignedURL(base+"/submit.php", data, channel["appkey"], false)}, nil
	case "codepay":
		payTypeID := "1"
		switch strings.TrimSpace(r.Get("paytype").String()) {
		case "wxpay", "weixin", "3":
			payTypeID = "3"
		case "qqpay", "2":
			payTypeID = "2"
		}
		data := map[string]string{
			"id":         channel["appid"],
			"type":       payTypeID,
			"price":      strconv.FormatFloat(price, 'f', 2, 64),
			"pay_id":     code,
			"notify_url": notifyURL,
			"return_url": notifyURL,
			"debug":      "1",
			"ac":         channel["act"],
			"param":      "",
		}
		if data["ac"] == "" {
			data["ac"] = channel["ac"]
		}
		return g.Map{"type": "url", "pay_url": paymentBuildSignedURL("https://api.xiuxiu888.com/creat_order/", data, channel["appkey"], true)}, nil
	case "zhapay":
		payTypeID := "1"
		switch strings.TrimSpace(r.Get("paytype").String()) {
		case "alipay", "2":
			payTypeID = "2"
		}
		data := map[string]string{
			"mch_uid":      channel["appid"],
			"pay_type_id":  payTypeID,
			"total_fee":    strconv.FormatFloat(price, 'f', 2, 64),
			"out_trade_no": code,
			"notify_url":   notifyURL,
			"return_url":   notifyURL,
			"debug":        "1",
			"mepay_type":   channel["act"],
			"return_type":  "1",
			"param":        "",
		}
		return g.Map{"type": "url", "pay_url": paymentBuildSignedURL("https://www.zhapay.com/mapay.html", data, channel["appkey"], true)}, nil
	case "alipay":
		data := map[string]string{
			"service":        "create_direct_pay_by_user",
			"payment_type":   "1",
			"quantity":       "1",
			"_input_charset": "utf-8",
			"partner":        channel["appid"],
			"seller_email":   channel["account"],
			"out_trade_no":   code,
			"notify_url":     notifyURL,
			"return_url":     notifyURL,
			"subject":        "积分充值（UID：" + gconv.String(order["user_id"]) + "）",
			"total_fee":      strconv.FormatFloat(price, 'f', 2, 64),
		}
		return g.Map{"type": "url", "pay_url": paymentBuildSignedURL("https://mapi.alipay.com/gateway.do", data, channel["appkey"], false)}, nil
	case "alipay_f2f":
		return paymentAlipayF2F(channel, code, price, notifyURL, gconv.Int(order["user_id"]))
	case "weixin":
		return paymentWeixinNative(channel, code, price, notifyURL, clientIP, gconv.Int(order["user_id"]))
	case "jeepay":
		return paymentJeepayUnified(channel, code, price, notifyURL, clientIP, r)
	case "card":
		if channel["url"] == "" {
			return nil, fmt.Errorf("卡密支付地址未配置")
		}
		return g.Map{"type": "url", "pay_url": channel["url"]}, nil
	default:
		return nil, fmt.Errorf("暂不支持的支付方式: %s", payType)
	}
}

func paymentWeixinNative(channel map[string]string, code string, price float64, notifyURL, clientIP string, userID int) (g.Map, error) {
	data := map[string]string{
		"appid":            channel["appid"],
		"mch_id":           channel["mchid"],
		"nonce_str":        strings.ToUpper(paymentMD5(fmt.Sprintf("%d%d", time.Now().UnixNano(), userID))[:16]),
		"body":             "积分充值（UID：" + strconv.Itoa(userID) + "）",
		"fee_type":         "CNY",
		"out_trade_no":     code,
		"total_fee":        strconv.Itoa(int(math.Floor(price*100 + 0.5))),
		"spbill_create_ip": clientIP,
		"notify_url":       notifyURL,
		"trade_type":       "NATIVE",
		"product_id":       "1",
	}
	data["sign"] = paymentWeixinSign(data, channel["appkey"])
	var buf bytes.Buffer
	buf.WriteString("<xml>")
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		var escaped bytes.Buffer
		_ = xml.EscapeText(&escaped, []byte(data[k]))
		buf.WriteString("<" + k + "><![CDATA[" + data[k] + "]]></" + k + ">")
	}
	buf.WriteString("</xml>")
	resp, err := http.Post("https://api.mch.weixin.qq.com/pay/unifiedorder", "application/xml", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, fmt.Errorf("微信下单请求失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var parsed struct {
		XMLName    xml.Name `xml:"xml"`
		ReturnCode string   `xml:"return_code"`
		ReturnMsg  string   `xml:"return_msg"`
		ResultCode string   `xml:"result_code"`
		ErrCodeDes string   `xml:"err_code_des"`
		CodeURL    string   `xml:"code_url"`
	}
	if err := xml.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("微信下单响应解析失败: %w", err)
	}
	if parsed.ReturnCode != "SUCCESS" || parsed.ResultCode != "SUCCESS" || parsed.CodeURL == "" {
		msg := parsed.ErrCodeDes
		if msg == "" {
			msg = parsed.ReturnMsg
		}
		if msg == "" {
			msg = "微信下单失败"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return g.Map{
		"type":     "qrcode",
		"code_url": parsed.CodeURL,
		"pay_url":  parsed.CodeURL,
	}, nil
}

func paymentAlipayF2F(channel map[string]string, code string, price float64, notifyURL string, userID int) (g.Map, error) {
	block, _ := pem.Decode([]byte(channel["app_private_key"]))
	if block == nil {
		return nil, fmt.Errorf("支付宝应用私钥格式错误")
	}
	privateKey, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		privateKey, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	}
	if err != nil {
		return nil, fmt.Errorf("支付宝应用私钥格式错误: %w", err)
	}
	key, ok := privateKey.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("支付宝应用私钥必须为 RSA")
	}
	params := map[string]string{
		"app_id": channel["appid"], "method": "alipay.trade.precreate", "format": "JSON",
		"charset": "utf-8", "sign_type": "RSA2", "timestamp": time.Now().Format("2006-01-02 15:04:05"),
		"version": "1.0", "notify_url": notifyURL,
		"biz_content": fmt.Sprintf(`{"out_trade_no":"%s","total_amount":"%.2f","subject":"积分充值（UID：%d）"}`, code, price, userID),
	}
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, key+"="+params[key])
	}
	hash := sha256.Sum256([]byte(strings.Join(pairs, "&")))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
	if err != nil {
		return nil, fmt.Errorf("支付宝请求签名失败: %w", err)
	}
	params["sign"] = base64.StdEncoding.EncodeToString(signature)
	values := url.Values{}
	for key, value := range params {
		values.Set(key, value)
	}
	resp, err := http.PostForm("https://openapi.alipay.com/gateway.do", values)
	if err != nil {
		return nil, fmt.Errorf("支付宝下单请求失败: %w", err)
	}
	defer resp.Body.Close()
	var result map[string]map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("支付宝响应解析失败: %w", err)
	}
	qr := gconv.String(result["alipay_trade_precreate_response"]["qr_code"])
	if qr == "" {
		return nil, fmt.Errorf("支付宝未返回二维码")
	}
	return g.Map{"type": "qrcode", "code_url": qr, "pay_url": qr}, nil
}

func paymentJeepayUnified(channel map[string]string, code string, price float64, notifyURL, clientIP string, r *ghttp.Request) (g.Map, error) {
	base := strings.TrimRight(channel["api_url"], "/")
	if base == "" {
		return nil, fmt.Errorf("JeePay 接口地址未配置")
	}
	way := "ALI_WAP"
	ways := strings.Split(channel["way_codes"], ",")
	if len(ways) > 0 && strings.TrimSpace(ways[0]) != "" {
		way = strings.TrimSpace(ways[0])
	}
	requested := strings.ToUpper(strings.TrimSpace(r.Get("paytype").String()))
	if requested != "" {
		for _, candidate := range ways {
			if strings.EqualFold(strings.TrimSpace(candidate), requested) {
				way = requested
				break
			}
		}
	}
	data := map[string]string{
		"version":      "1.0",
		"signType":     "MD5",
		"reqTime":      strconv.FormatInt(time.Now().UnixMilli(), 10),
		"mchNo":        channel["mch_no"],
		"appId":        channel["appid"],
		"mchOrderNo":   code,
		"wayCode":      way,
		"amount":       strconv.Itoa(int(math.Floor(price*100 + 0.5))),
		"currency":     "CNY",
		"clientIp":     clientIP,
		"subject":      "积分充值（UID：" + strconv.Itoa(appUserID(r)) + "）",
		"body":         "积分充值",
		"notifyUrl":    notifyURL,
		"returnUrl":    notifyURL,
		"channelExtra": `{"payDataType":"payurl"}`,
	}
	data["sign"] = paymentJeepaySign(data, channel["appkey"])
	payload, _ := json.Marshal(data)
	resp, err := http.Post(base+"/api/pay/unifiedOrder", "application/json", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("JeePay 下单请求失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var result struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			PayData string `json:"payData"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &result) != nil || result.Code != 0 || result.Data.PayData == "" {
		msg := result.Msg
		if msg == "" {
			msg = "JeePay 下单失败"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return g.Map{"type": "url", "pay_url": result.Data.PayData}, nil
}

// GoPay POST /api/v1/payment/gopay
func (c *PaymentController) GoPay(r *ghttp.Request) {
	orderCode := strings.TrimSpace(r.Get("order_code").String())
	if orderCode == "" {
		orderCode = strings.TrimSpace(r.Get("order_id").String())
	}
	if orderCode == "" {
		writePaymentJSON(r, 1002, "缺少订单号", nil)
		return
	}
	order, err := paymentOrderByCode(r, orderCode, true)
	if err != nil {
		writePaymentJSON(r, 1002, err.Error(), nil)
		return
	}
	if gconv.Int(order["order_status"]) == 1 {
		writePaymentJSON(r, 1002, "订单已支付", nil)
		return
	}
	payType := strings.TrimSpace(r.Get("payment").String())
	if payType == "" {
		payType = strings.TrimSpace(r.Get("pay_type").String())
	}
	if payType == "" {
		payType = gconv.String(order["order_pay_type"])
	}
	pay := paymentPayMap()
	if !paymentEnabled(pay) || !paymentChannelReady(payType, paymentChannelMap(pay, payType)) {
		writePaymentJSON(r, 1002, "支付方式未配置: "+payType, nil)
		return
	}
	result, err := paymentGatewayParams(payType, pay, r, order)
	if err != nil {
		writePaymentJSON(r, 1002, err.Error(), nil)
		return
	}
	result["order_code"] = orderCode
	result["pay_type"] = payType
	writePaymentJSON(r, 1, "success", result)
}

// PaymentOrders GET /api/v1/payment/orders
func (c *PaymentController) PaymentOrders(r *ghttp.Request) {
	uid := appUserID(r)
	if uid <= 0 {
		writePaymentJSON(r, 1001, "请先登录", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		writePaymentJSON(r, 5003, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	records, _ := db.Model(cfg.Database.Prefix+"order").
		Where("user_id", uid).
		OrderDesc("order_id").Limit(50).All()
	list := make([]g.Map, 0, len(records))
	for _, record := range records {
		list = append(list, g.Map{
			"order_code":     record["order_code"].String(),
			"order_price":    gconv.Float64(record["order_price"]),
			"order_points":   gconv.Int(record["order_points"]),
			"order_status":   gconv.Int(record["order_status"]),
			"order_pay_type": record["order_pay_type"].String(),
			"order_time":     gconv.Int64(record["order_time"]),
			"order_pay_time": gconv.Int64(record["order_pay_time"]),
		})
	}
	writePaymentJSON(r, 1, "success", g.Map{"list": list})
}

// PaymentOrderStatus GET /api/v1/payment/order_status
func (c *PaymentController) PaymentOrderStatus(r *ghttp.Request) {
	orderCode := strings.TrimSpace(r.Get("order_code").String())
	if orderCode == "" {
		orderCode = strings.TrimSpace(r.Get("order_id").String())
	}
	order, err := paymentOrderByCode(r, orderCode, true)
	if err != nil {
		writePaymentJSON(r, 1002, err.Error(), nil)
		return
	}
	writePaymentJSON(r, 1, "success", g.Map{
		"order_code":   order["order_code"],
		"order_status": order["order_status"],
		"order_points": order["order_points"],
		"order_price":  order["order_price"],
		"pay_time":     order["order_pay_time"],
	})
}

// notifyOrder marks an order paid and delivers points/VIP exactly once.
func notifyOrder(orderCode, payType string, amount float64) error {
	db, err := service.GetDB()
	if err != nil || db == nil {
		return fmt.Errorf("数据库连接失败")
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix

	current, err := db.Model(prefix+"order").Where("order_code", orderCode).One()
	if err != nil || current == nil || current.IsEmpty() {
		return fmt.Errorf("订单不存在")
	}
	if gconv.Int(current["order_status"]) == 1 {
		return nil
	}
	if amount > 0 && math.Abs(amount-gconv.Float64(current["order_price"])) > 0.02 {
		return fmt.Errorf("支付金额与订单金额不一致")
	}

	err = db.Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		order, err := tx.Model(prefix+"order").Where("order_code", orderCode).One()
		if err != nil || order == nil || order.IsEmpty() {
			return fmt.Errorf("订单不存在")
		}
		if gconv.Int(order["order_status"]) == 1 {
			return nil
		}
		result, err := tx.Model(prefix+"order").
			Data(g.Map{"order_status": 1, "order_pay_type": payType, "order_pay_time": time.Now().Unix()}).
			Where("order_code", orderCode).Where("order_status", 0).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected < 1 {
			return nil
		}
		uid := gconv.Int(order["user_id"])
		points := gconv.Int(order["order_points"])
		remarks := order["order_remarks"].String()

		// 商城会员套餐金额购买：订单备注格式 mall_goods:{id}:{name}
		if strings.HasPrefix(strings.TrimSpace(remarks), "mall_goods:") {
			parts := strings.SplitN(strings.TrimPrefix(strings.TrimSpace(remarks), "mall_goods:"), ":", 2)
			goodsID := 0
			if len(parts) > 0 {
				goodsID = gconv.Int(parts[0])
			}
			goods, _ := tx.Model(prefix+"mall_goods").Where("mall_goods_id", goodsID).Where("mall_goods_status", 1).One()
			if goods != nil {
				ext := g.Map{}
				if raw := goods["mall_goods_ext"].String(); raw != "" {
					_ = json.Unmarshal([]byte(raw), &ext)
				}
				groupID := gconv.Int(ext["group_id"])
				days := gconv.Int(ext["days"])
				if groupID > 0 && days > 0 {
					user, _ := tx.Model(prefix+"user").Where("user_id", uid).One()
					end := int64(0)
					if user != nil {
						end = gconv.Int64(user["user_end_time"])
					}
					now := time.Now().Unix()
					if end < now {
						end = now
					}
					end = end + int64(days)*86400
					if _, err = tx.Model(prefix+"user").Where("user_id", uid).Data(g.Map{"group_id": groupID, "user_end_time": end}).Update(); err != nil {
						return err
					}
				}
				// 可选：金额套餐附带赠送积分（如果商品配置了积分）
				bonus := gconv.Int(goods["mall_goods_points"])
				if bonus > 0 {
					points = bonus
				} else {
					points = 0
				}
			} else {
				points = 0
			}
		}

		if points > 0 {
			if _, err = tx.Model(prefix+"user").
				Data(g.Map{"user_points": gdb.Raw("user_points+" + strconv.Itoa(points))}).
				Where("user_id", uid).Update(); err != nil {
				return err
			}
			if _, err = tx.Model(prefix + "plog").Data(g.Map{
				"user_id":      uid,
				"plog_type":    1,
				"plog_points":  points,
				"plog_time":    time.Now().Unix(),
				"plog_remarks": orderCode,
			}).Insert(); err != nil {
				return err
			}
		}
		if strings.Contains(remarks, "member_upgrade") {
			if err := applyMemberUpgrade(ctx, tx, prefix, uid, orderCode, remarks); err != nil {
				return err
			}
		}
		return nil
	})
	// Rebuild after commit so order_paid_amount sees the paid order.
	if err == nil {
		appAnalyticsRebuildDay(time.Now().Format("2006-01-02"))
	}
	return err
}

func applyMemberUpgrade(ctx context.Context, tx gdb.TX, prefix string, uid int, orderCode, remarks string) error {
	var payload map[string]interface{}
	if json.Unmarshal([]byte(remarks), &payload) != nil {
		return nil
	}
	groupID := gconv.Int(payload["group_id"])
	days := gconv.Int(payload["days"])
	if groupID <= 0 || days <= 0 {
		return nil
	}
	user, err := tx.Model(prefix+"user").Where("user_id", uid).One()
	if err != nil || user == nil || user.IsEmpty() {
		return fmt.Errorf("用户不存在")
	}
	endTime := gconv.Int64(user["user_end_time"])
	now := time.Now().Unix()
	if endTime < now {
		endTime = now
	}
	endTime += int64(days) * 86400
	_, err = tx.Model(prefix+"user").
		Data(g.Map{"group_id": strconv.Itoa(groupID), "user_end_time": endTime}).
		Where("user_id", uid).Update()
	if err != nil {
		return err
	}
	_, err = tx.Model(prefix + "plog").Data(g.Map{
		"user_id":      uid,
		"plog_type":    2,
		"plog_points":  0,
		"plog_time":    time.Now().Unix(),
		"plog_remarks": "member_upgrade:" + orderCode,
	}).Insert()
	return err
}

// Notify GET|POST /payment/notify/{pay_type}
func (c *PaymentController) Notify(r *ghttp.Request) {
	payType := strings.ToLower(strings.TrimSpace(r.Get("pay_type").String()))
	if payType == "" {
		payType = strings.ToLower(strings.TrimSpace(r.Get("payType").String()))
	}
	params := paymentCleanCallbackParams(paymentRequestParams(r))
	pay := paymentPayMap()
	channel := paymentChannelMap(pay, payType)
	secret := channel["appkey"]

	var orderCode string
	var amount float64
	var ok bool

	switch payType {
	case "epay":
		delete(params, "paytype")
		ok = paymentSignEqual(paymentSortedSign(params, secret, true), params["sign"])
		orderCode = params["out_trade_no"]
		amount = gconv.Float64(params["money"])
	case "codepay":
		delete(params, "paytype")
		ok = paymentSignEqual(paymentSortedSign(params, secret, false), params["sign"])
		ok = ok && params["pay_no"] != ""
		orderCode = params["pay_id"]
		amount = gconv.Float64(params["money"])
	case "zhapay":
		ok = paymentSignEqual(paymentSortedSign(params, secret, false), params["sign"])
		ok = ok && params["transaction_id"] != ""
		orderCode = params["out_trade_no"]
		amount = gconv.Float64(params["total_fee"])
	case "alipay":
		ok = paymentSignEqual(paymentSortedSign(params, secret, true), params["sign"])
		status := params["trade_status"]
		ok = ok && (status == "TRADE_SUCCESS" || status == "TRADE_FINISHED" || status == "SUCCESS")
		orderCode = params["out_trade_no"]
		amount = gconv.Float64(params["total_fee"])
	case "alipay_f2f":
		amount = gconv.Float64(params["total_amount"])
		orderCode = params["out_trade_no"]
		ok = paymentVerifyAlipayF2F(params, channel["alipay_public_key"]) &&
			(params["trade_status"] == "TRADE_SUCCESS" || params["trade_status"] == "TRADE_FINISHED")
		params["sign"] = ""
	case "weixin":
		ok = paymentSignEqual(paymentWeixinSign(params, secret), params["sign"])
		ok = ok && params["return_code"] == "SUCCESS" && params["result_code"] == "SUCCESS"
		orderCode = params["out_trade_no"]
		amount = gconv.Float64(params["total_fee"]) / 100
	case "jeepay":
		ok = paymentSignEqual(paymentJeepaySign(params, secret), params["sign"])
		ok = ok && params["state"] == "2"
		orderCode = params["mchOrderNo"]
		amount = gconv.Float64(params["amount"]) / 100
	case "card":
		ok = true
		orderCode = params["out_trade_no"]
		amount = gconv.Float64(params["money"])
	}

	if !ok || orderCode == "" {
		r.Response.Write("fail")
		return
	}
	if err := notifyOrder(orderCode, payType, amount); err != nil {
		r.Response.Write("fail")
		return
	}
	if payType == "weixin" {
		r.Response.Write("<xml><return_code><![CDATA[SUCCESS]]></return_code><return_msg><![CDATA[OK]]></return_msg></xml>")
		return
	}
	if payType == "jeepay" {
		r.Response.Write("SUCCESS")
		return
	}
	r.Response.Write("success")
}

// Return GET /payment/return/{pay_type} — 同步跳转，先确认再展示结果页。
func (c *PaymentController) Return(r *ghttp.Request) {
	c.Notify(r)
	html := `<!doctype html><html><head><meta charset="utf-8"><title>支付结果</title></head><body>` +
		`<div style="max-width:480px;margin:80px auto;text-align:center;font-family:sans-serif">` +
		`<h2 id="status">正在确认支付结果...</h2><p id="detail"></p>` +
		`<button id="back" style="display:none;padding:10px 24px" onclick="openApp()">返回APP</button>` +
		`</div><script>` +
		`var orderCode=` + strconv.Quote(strings.TrimSpace(r.Get("out_trade_no").String())) + `;` +
		`function openApp(){location.href='idsfun://payment/result?order_code='+encodeURIComponent(orderCode)}` +
		`fetch('/api/v1/payment/order_status?order_code='+encodeURIComponent(orderCode)).then(function(x){return x.json()}).then(function(res){` +
		`var paid=res&&res.code===1&&res.data&&Number(res.data.order_status)===1;` +
		`document.getElementById('status').textContent=paid?'支付成功':'支付结果确认中';` +
		`document.getElementById('detail').textContent=paid?('订单 '+orderCode+' 已到账'):'如已付款，请稍后在订单列表中刷新';` +
		`document.getElementById('back').style.display='block';` +
		`if(paid)setTimeout(openApp,800);}).catch(function(){` +
		`document.getElementById('status').textContent='支付结果确认中';document.getElementById('back').style.display='block';});` +
		`</script></body></html>`
	r.Response.Write(html)
}

// GetMemberInfo GET /api/v1/user/member — APP 会员页数据。
//
// 会员套餐只从后台“会员套餐”(mac_mall_goods, type=points/vip兼容) 读取；
// 后台没有配置时返回空列表，APP 不展示任何写死的会员套餐。
func (c *AppApiController) GetMemberInfo(r *ghttp.Request) {
	levels := make([]g.Map, 0)
	groupNames := map[int]string{}

	db, err := service.GetDB()
	if err == nil && db != nil {
		cfg := config.GetInstance()
		prefix := cfg.Database.Prefix

		groups, _ := db.Model(prefix + "group").All()
		for _, group := range groups {
			groupNames[group["group_id"].Int()] = group["group_name"].String()
		}

		records, _ := db.Model(prefix+"mall_goods").
			WhereIn("mall_goods_type", []string{"points", "vip"}).
			Where("mall_goods_status", 1).
			OrderAsc("mall_goods_sort").
			OrderDesc("mall_goods_id").
			All()
		for _, record := range records {
			ext := g.Map{}
			if raw := record["mall_goods_ext"].String(); raw != "" {
				_ = json.Unmarshal([]byte(raw), &ext)
			}
			groupID := gconv.Int(ext["group_id"])
			days := gconv.Int(ext["days"])
			if groupID <= 0 || days <= 0 {
				continue
			}
			points := record["mall_goods_points"].Int()
			price := gconv.String(ext["price"])
			levels = append(levels, g.Map{
				"goods_id":   record["mall_goods_id"].Int(),
				"name":       record["mall_goods_name"].String(),
				"points":     points,
				"price":      price,
				"group_id":   groupID,
				"group_name": groupNames[groupID],
				"days":       days,
			})
		}
	}

	current := g.Map{
		"group_id":   0,
		"group_name": "",
		"end_time":   0,
		"is_vip":     false,
	}
	if uid := appUserID(r); uid > 0 && db != nil {
		cfg := config.GetInstance()
		if user, uerr := db.Model(cfg.Database.Prefix+"user").Where("user_id", uid).One(); uerr == nil && user != nil {
			groupID := user["group_id"].Int()
			endTime := user["user_end_time"].Int64()
			current["group_id"] = groupID
			current["group_name"] = groupNames[groupID]
			current["end_time"] = endTime
			current["is_vip"] = groupID > 2 && endTime > time.Now().Unix()
		}
	}

	goods := make([]g.Map, 0)
	if err == nil && db != nil {
		cfg := config.GetInstance()
		prefix := cfg.Database.Prefix
		records, _ := db.Model(prefix+"mall_goods").
			WhereIn("mall_goods_type", []string{"points", "vip"}).
			Where("mall_goods_status", 1).
			OrderAsc("mall_goods_sort").
			OrderDesc("mall_goods_id").
			All()
		for _, record := range records {
			ext := g.Map{}
			if raw := record["mall_goods_ext"].String(); raw != "" {
				_ = json.Unmarshal([]byte(raw), &ext)
			}
			item := g.Map{
				"goods_id":   record["mall_goods_id"].Int(),
				"name":       record["mall_goods_name"].String(),
				"type":       record["mall_goods_type"].String(),
				"points":     record["mall_goods_points"].Int(),
				"price":      gconv.String(ext["price"]),
				"group_id":   gconv.Int(ext["group_id"]),
				"group_name": groupNames[gconv.Int(ext["group_id"])],
				"days":       gconv.Int(ext["days"]),
			}
			goods = append(goods, item)
		}
	}

	c.writeAppJSON(r, 1, "success", g.Map{
		"enabled": len(levels) > 0,
		"levels":  levels,
		"goods":   goods,
		"current": current,
	})
}

// RedeemCard POST /api/v1/user/card_redeem — 充值卡兑换（对接后台充值卡管理）。
func (c *AppApiController) RedeemCard(r *ghttp.Request) {
	uid := appUserID(r)
	if uid <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	code := strings.TrimSpace(r.Get("code").String())
	pwd := strings.TrimSpace(r.Get("pwd").String())
	// 兼容：用户输入卡密（card_pwd）或卡号（card_no）
	if code == "" {
		code = pwd
	}
	if code == "" {
		c.writeAppJSON(r, 0, "请输入充值卡密", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix
	cardTable := prefix + "card"
	card, _ := db.Model(cardTable).Where("card_pwd", code).One()
	if card == nil {
		card, _ = db.Model(cardTable).Where("card_no", code).One()
	}
	if card == nil {
		c.writeAppJSON(r, 0, "充值卡不存在或卡密错误", nil)
		return
	}
	if card["card_use_status"].Int() == 1 {
		c.writeAppJSON(r, 0, "充值卡已使用", nil)
		return
	}
	// 未售出卡不允许兑换
	if card["card_sale_status"].Int() != 1 {
		c.writeAppJSON(r, 0, "充值卡未售出", nil)
		return
	}
	now := time.Now().Unix()
	points := card["card_points"].Int()
	_, err = db.Model(cardTable).Where("card_id", card["card_id"].Int()).Where("card_use_status", 0).Data(g.Map{
		"card_use_status": 1,
		"card_use_time":   now,
		"user_id":         uid,
	}).Update()
	if err != nil {
		c.writeAppJSON(r, 0, "兑换失败", nil)
		return
	}
	if points > 0 {
		_, _ = db.Model(prefix+"user").Where("user_id", uid).Increment("user_points", points)
		// 记录积分日志（尽量兼容）
		_, _ = db.Model(prefix + "plog").Data(g.Map{
			"user_id":      uid,
			"plog_type":    1,
			"plog_points":  points,
			"plog_time":    now,
			"plog_remarks": "充值卡兑换",
		}).Insert()
	}
	c.writeAppJSON(r, 1, "兑换成功", g.Map{"points": points})
}

// MallBuy POST /api/v1/mall/buy — 积分商城购买（支持积分/金额价格展示；优先积分购买）。
func (c *AppApiController) MallBuy(r *ghttp.Request) {
	uid := appUserID(r)
	if uid <= 0 {
		c.writeAppJSON(r, 0, "请先登录", nil)
		return
	}
	goodsID := r.Get("goods_id").Int()
	payType := strings.TrimSpace(r.Get("pay_type").String()) // points|money
	if goodsID <= 0 {
		c.writeAppJSON(r, 0, "参数错误", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 0, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	prefix := cfg.Database.Prefix
	record, _ := db.Model(prefix+"mall_goods").Where("mall_goods_id", goodsID).Where("mall_goods_status", 1).One()
	if record == nil {
		c.writeAppJSON(r, 0, "商品不存在", nil)
		return
	}
	typ := record["mall_goods_type"].String()
	pointsPrice := record["mall_goods_points"].Int()
	ext := g.Map{}
	if raw := record["mall_goods_ext"].String(); raw != "" {
		_ = json.Unmarshal([]byte(raw), &ext)
	}
	moneyPrice := gconv.Float64(ext["price"])
	if payType == "" {
		if pointsPrice > 0 {
			payType = "points"
		} else if moneyPrice > 0 {
			payType = "money"
		}
	}
	if payType == "money" {
		if moneyPrice <= 0 {
			c.writeAppJSON(r, 0, "该商品不支持金额购买", nil)
			return
		}
		// 复用现有支付下单接口逻辑：创建订单
		orderCode := fmt.Sprintf("MALL%d%d", time.Now().UnixNano(), uid)
		_, err = db.Model(prefix + "order").Data(g.Map{
			"user_id":       uid,
			"order_code":    orderCode,
			"order_price":   moneyPrice,
			"order_status":  0,
			"order_time":    time.Now().Unix(),
			"order_points":  0,
			"order_remarks": fmt.Sprintf("mall_goods:%d:%s", goodsID, record["mall_goods_name"].String()),
		}).Insert()
		if err != nil {
			c.writeAppJSON(r, 0, "创建订单失败", nil)
			return
		}
		c.writeAppJSON(r, 1, "订单已创建，请前往支付", g.Map{"order_code": orderCode, "price": moneyPrice, "pay_type": "money"})
		return
	}
	// points
	if pointsPrice <= 0 {
		c.writeAppJSON(r, 0, "该商品不支持积分购买", nil)
		return
	}
	user, _ := db.Model(prefix+"user").Where("user_id", uid).One()
	if user == nil {
		c.writeAppJSON(r, 0, "用户不存在", nil)
		return
	}
	if user["user_points"].Int() < pointsPrice {
		c.writeAppJSON(r, 0, "积分不足", nil)
		return
	}
	now := time.Now().Unix()
	// deduct points
	_, err = db.Model(prefix+"user").Where("user_id", uid).Where("user_points >= ?", pointsPrice).Decrement("user_points", pointsPrice)
	if err != nil {
		c.writeAppJSON(r, 0, "扣除积分失败", nil)
		return
	}
	// apply effect
	switch typ {
	case "vip":
		groupID := gconv.Int(ext["group_id"])
		days := gconv.Int(ext["days"])
		if groupID > 0 && days > 0 {
			end := user["user_end_time"].Int64()
			if end < now {
				end = now
			}
			end = end + int64(days)*86400
			_, _ = db.Model(prefix+"user").Where("user_id", uid).Data(g.Map{"group_id": groupID, "user_end_time": end}).Update()
		}
	case "points":
		// 积分套餐：可配置会员组/VIP天数（用于积分兑换会员时长）
		groupID := gconv.Int(ext["group_id"])
		days := gconv.Int(ext["days"])
		if groupID > 0 && days > 0 {
			end := user["user_end_time"].Int64()
			if end < now {
				end = now
			}
			end = end + int64(days)*86400
			_, _ = db.Model(prefix+"user").Where("user_id", uid).Data(g.Map{"group_id": groupID, "user_end_time": end}).Update()
		}
		add := gconv.Int(ext["add_points"])
		if add <= 0 {
			add = gconv.Int(ext["points"])
		}
		if add > 0 {
			_, _ = db.Model(prefix+"user").Where("user_id", uid).Increment("user_points", add)
		}
	case "money":
		// 金额商品用积分购买时无额外发放逻辑（可按需扩展）
	}
	_, _ = db.Model(prefix + "plog").Data(g.Map{
		"user_id":      uid,
		"plog_type":    2,
		"plog_points":  -pointsPrice,
		"plog_time":    now,
		"plog_remarks": fmt.Sprintf("积分商城购买:%s", record["mall_goods_name"].String()),
	}).Insert()
	c.writeAppJSON(r, 1, "购买成功", g.Map{"goods_id": goodsID})
}

// GetUserInfo GET /api/v1/user/info — 支付后刷新积分、用户组和 VIP 到期时间。
func (c *AppApiController) GetUserInfo(r *ghttp.Request) {
	uid := appUserID(r)
	if uid <= 0 {
		c.writeAppJSON(r, 1001, "请先登录", nil)
		return
	}
	db, err := service.GetDB()
	if err != nil || db == nil {
		c.writeAppJSON(r, 5003, "数据库连接失败", nil)
		return
	}
	cfg := config.GetInstance()
	user, err := db.Model(cfg.Database.Prefix+"user").Where("user_id", uid).One()
	if err != nil || user == nil || user.IsEmpty() {
		c.writeAppJSON(r, 1002, "用户不存在", nil)
		return
	}
	c.writeAppJSON(r, 1, "success", g.Map{
		"user_id":        uid,
		"user_name":      user["user_name"].String(),
		"user_nick_name": user["user_nick_name"].String(),
		"user_portrait":  user["user_portrait"].String(),
		"user_phone":     user["user_phone"].String(),
		"user_email":     user["user_email"].String(),
		"user_qq":        user["user_qq"].String(),
		"user_gender":    user["user_gender"].String(),
		"user_birthday":  user["user_birthday"].String(),
		"user_points":    gconv.Int(user["user_points"]),
		"group_id":       user["group_id"].String(),
		"user_end_time":  gconv.Int64(user["user_end_time"]),
	})
}

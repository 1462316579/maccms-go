package controller

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/config"
	"maccms-go/internal/service"
)

// TV 扫码登录票据状态。QR 里只包含 ticket，secret 只下发给创建票据的 TV。
const (
	tvTicketPending   = 0
	tvTicketConfirmed = 1
	tvTicketConsumed  = 2
	tvTicketExpired   = 3
	tvTicketCanceled  = 4

	tvTicketTTLSeconds  = 300
	tvTicketPollSeconds = 2
)

// TvLoginController implements /api/v1/tv/ticket/* endpoints used by the
// Android TV client and the mobile "扫一扫" confirmation page.
type TvLoginController struct{}

func NewTvLoginController() *TvLoginController {
	return &TvLoginController{}
}

func (c *TvLoginController) writeJSON(r *ghttp.Request, code int, msg string, data interface{}) {
	NewAppApiController().writeAppJSON(r, code, msg, data)
}

func tvRandomHex(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func tvSecretHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func tvTicketStatusText(status int) string {
	switch status {
	case tvTicketPending:
		return "pending"
	case tvTicketConfirmed:
		return "confirmed"
	case tvTicketConsumed:
		return "consumed"
	case tvTicketExpired:
		return "expired"
	case tvTicketCanceled:
		return "canceled"
	default:
		return "unknown"
	}
}

func tvTicketTable() (gdb.DB, string, error) {
	db, err := service.GetDB()
	if err != nil || db == nil {
		if err == nil {
			err = fmt.Errorf("数据库连接失败")
		}
		return nil, "", err
	}
	return db, config.GetInstance().Database.Prefix + "tv_login_ticket", nil
}

// Create issues a new public ticket plus a TV-only secret. The QR code only
// carries the ticket, so scanning it cannot reveal the exchange secret.
func (c *TvLoginController) Create(r *ghttp.Request) {
	db, table, err := tvTicketTable()
	if err != nil {
		c.writeJSON(r, 0, err.Error(), nil)
		return
	}

	ticket, err := tvRandomHex(16)
	if err != nil {
		c.writeJSON(r, 0, "生成登录票据失败", nil)
		return
	}
	secret, err := tvRandomHex(32)
	if err != nil {
		c.writeJSON(r, 0, "生成登录票据失败", nil)
		return
	}

	clientID := strings.TrimSpace(r.Get("client_id").String())
	if len(clientID) > 64 {
		clientID = clientID[:64]
	}
	deviceName := strings.TrimSpace(r.Get("device_name").String())
	if deviceName == "" {
		deviceName = "TV 设备"
	}
	if len(deviceName) > 128 {
		deviceName = deviceName[:128]
	}
	userAgent := r.GetHeader("User-Agent")
	if len(userAgent) > 255 {
		userAgent = userAgent[:255]
	}

	now := time.Now().Unix()
	_, err = db.Model(table).Insert(g.Map{
		"ticket":      ticket,
		"secret_hash": tvSecretHash(secret),
		"status":      tvTicketPending,
		"user_id":     0,
		"client_id":   clientID,
		"device_name": deviceName,
		"login_ip":    ipToLong(r.GetClientIp()),
		"user_agent":  userAgent,
		"created_at":  now,
		"expires_at":  now + tvTicketTTLSeconds,
	})
	if err != nil {
		c.writeJSON(r, 0, "保存登录票据失败", nil)
		return
	}

	c.writeJSON(r, 1, "success", g.Map{
		"ticket":        ticket,
		"secret":        secret,
		"qr_url":        "idsfun://tv-login?ticket=" + url.QueryEscape(ticket),
		"expires_in":    tvTicketTTLSeconds,
		"poll_interval": tvTicketPollSeconds,
	})
}

// Detail lets the scanned phone show what it is about to authorize without
// exposing the TV secret.
func (c *TvLoginController) Detail(r *ghttp.Request) {
	db, table, err := tvTicketTable()
	if err != nil {
		c.writeJSON(r, 0, err.Error(), nil)
		return
	}
	ticket := strings.TrimSpace(r.Get("ticket").String())
	if ticket == "" {
		c.writeJSON(r, 0, "二维码无效", nil)
		return
	}
	record, err := db.Model(table).Where("ticket", ticket).One()
	if err != nil || record == nil {
		c.writeJSON(r, 0, "二维码无效或已过期", nil)
		return
	}

	now := time.Now().Unix()
	status := gconv.Int(record["status"])
	expiresAt := gconv.Int64(record["expires_at"])
	if status == tvTicketPending && expiresAt <= now {
		_, _ = db.Model(table).Where("ticket", ticket).
			Where("status", tvTicketPending).
			Update(g.Map{"status": tvTicketExpired})
		status = tvTicketExpired
	}
	if status != tvTicketPending {
		c.writeJSON(r, 1, "success", g.Map{
			"status":     tvTicketStatusText(status),
			"statusText": tvTicketStatusText(status),
		})
		return
	}

	c.writeJSON(r, 1, "success", g.Map{
		"ticket":        ticket,
		"status":        tvTicketStatusText(status),
		"device_name":   gconv.String(record["device_name"]),
		"expires_in":    expiresAt - now,
		"poll_interval": tvTicketPollSeconds,
	})
}

// Confirm is called by the logged-in phone after scanning the TV QR code.
// The authenticated user is always taken from the request token, never from
// request parameters.
func (c *TvLoginController) Confirm(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeJSON(r, 0, "请先登录后再确认", nil)
		return
	}
	ticket := strings.TrimSpace(r.Get("ticket").String())
	if ticket == "" {
		c.writeJSON(r, 0, "二维码无效", nil)
		return
	}

	db, table, err := tvTicketTable()
	if err != nil {
		c.writeJSON(r, 0, err.Error(), nil)
		return
	}
	now := time.Now().Unix()
	result, err := db.Model(table).
		Where("ticket", ticket).
		Where("status", tvTicketPending).
		Where("expires_at >", now).
		Update(g.Map{
			"status":       tvTicketConfirmed,
			"user_id":      userID,
			"confirmed_at": now,
		})
	if err != nil || result == nil {
		c.writeJSON(r, 0, "确认失败", nil)
		return
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		c.writeJSON(r, 0, "二维码已过期或已被确认", nil)
		return
	}

	record, _ := db.Model(table).Where("ticket", ticket).One()
	deviceName := "TV 设备"
	if record != nil && gconv.String(record["device_name"]) != "" {
		deviceName = gconv.String(record["device_name"])
	}
	c.writeJSON(r, 1, "已在手机端确认", g.Map{
		"status":      tvTicketStatusText(tvTicketConfirmed),
		"device_name": deviceName,
	})
}

// Status is polled by the TV with both the public ticket and its private
// secret. When the ticket has been confirmed it is atomically consumed and a
// normal APP token is returned, which works for user/history/favorite APIs.
func (c *TvLoginController) Status(r *ghttp.Request) {
	ticket := strings.TrimSpace(r.Get("ticket").String())
	secret := strings.TrimSpace(r.Get("secret").String())
	if ticket == "" || secret == "" {
		c.writeJSON(r, 0, "登录参数不完整", nil)
		return
	}

	db, table, err := tvTicketTable()
	if err != nil {
		c.writeJSON(r, 0, err.Error(), nil)
		return
	}

	record, err := db.Model(table).Where("ticket", ticket).One()
	if err != nil || record == nil {
		c.writeJSON(r, 0, "登录票据不存在", nil)
		return
	}
	if subtle.ConstantTimeCompare(
		[]byte(gconv.String(record["secret_hash"])),
		[]byte(tvSecretHash(secret)),
	) != 1 {
		c.writeJSON(r, 0, "登录票据校验失败", nil)
		return
	}

	now := time.Now().Unix()
	status := gconv.Int(record["status"])
	if status == tvTicketPending && gconv.Int64(record["expires_at"]) <= now {
		_, _ = db.Model(table).Where("ticket", ticket).
			Where("status", tvTicketPending).
			Update(g.Map{"status": tvTicketExpired})
		status = tvTicketExpired
	}

	switch status {
	case tvTicketPending:
		c.writeJSON(r, 1, "success", g.Map{
			"status":        tvTicketStatusText(tvTicketPending),
			"expires_in":    gconv.Int64(record["expires_at"]) - now,
			"poll_interval": tvTicketPollSeconds,
		})
		return
	case tvTicketExpired, tvTicketCanceled, tvTicketConsumed:
		c.writeJSON(r, 0, "二维码已失效，请重新登录", g.Map{
			"status": tvTicketStatusText(status),
		})
		return
	case tvTicketConfirmed:
		// 条件更新保证票据只能换取一次 token。
		result, err := db.Model(table).
			Where("ticket", ticket).
			Where("status", tvTicketConfirmed).
			Where("secret_hash", tvSecretHash(secret)).
			Update(g.Map{
				"status":      tvTicketConsumed,
				"consumed_at": now,
			})
		if err != nil || result == nil {
			c.writeJSON(r, 0, "换取登录信息失败", nil)
			return
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			c.writeJSON(r, 0, "二维码已使用，请重新登录", g.Map{
				"status": tvTicketStatusText(tvTicketConsumed),
			})
			return
		}
	default:
		c.writeJSON(r, 0, "登录票据状态异常", nil)
		return
	}

	userID := gconv.Int(record["user_id"])
	if userID <= 0 {
		c.writeJSON(r, 0, "登录信息无效", nil)
		return
	}
	userPayload, err := tvUserPayload(db, config.GetInstance().Database.Prefix, userID)
	if err != nil {
		c.writeJSON(r, 0, err.Error(), nil)
		return
	}
	token := issueAppToken(userID)
	c.writeJSON(r, 1, "登录成功", g.Map{
		"status": tvTicketStatusText(tvTicketConsumed),
		"token":  token,
		"user":   userPayload,
	})
}

func tvUserPayload(db gdb.DB, prefix string, userID int) (g.Map, error) {
	record, err := db.Model(prefix+"user").Where("user_id", userID).One()
	if err != nil || record == nil {
		return nil, fmt.Errorf("用户不存在")
	}
	if gconv.Int(record["user_status"]) != 1 {
		return nil, fmt.Errorf("账号已被禁用")
	}
	return g.Map{
		"user_id":        userID,
		"user_name":      gconv.String(record["user_name"]),
		"user_nick_name": gconv.String(record["user_nick_name"]),
		"user_portrait":  gconv.String(record["user_portrait"]),
		"user_qq":        gconv.String(record["user_qq"]),
		"user_points":    gconv.Int(record["user_points"]),
		"group_id":       gconv.String(record["group_id"]),
		"user_end_time":  gconv.Int64(record["user_end_time"]),
	}, nil
}

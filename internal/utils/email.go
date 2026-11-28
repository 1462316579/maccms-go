package utils

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
)

// EmailConfig holds SMTP email configuration.
type EmailConfig struct {
	Host     string // SMTP server host (e.g. smtp.qq.com)
	Port     string // SMTP server port (e.g. 587, 465)
	Username string // SMTP username (sender email)
	Password string // SMTP password or authorization code
	Secure   string // "tls", "ssl", or ""
	Nick     string // Sender display name
}

// SendMail sends an email via SMTP.
// Supports TLS (STARTTLS) for port 587 and implicit SSL/TLS for port 465.
func SendMail(to, subject, body string, cfg EmailConfig) error {
	if cfg.Host == "" || cfg.Port == "" {
		return fmt.Errorf("邮件发送配置不完整，请先配置SMTP服务器地址和端口")
	}
	if cfg.Username == "" || cfg.Password == "" {
		return fmt.Errorf("邮件发送配置不完整，请先配置SMTP用户名和密码")
	}
	if to == "" {
		return fmt.Errorf("收件人地址不能为空")
	}
	if subject == "" {
		return fmt.Errorf("邮件标题不能为空")
	}

	from := cfg.Username
	if cfg.Nick != "" {
		from = fmt.Sprintf("%s <%s>", cfg.Nick, cfg.Username)
	}

	// Build email message
	msg := buildMessage(from, cfg.Username, to, subject, body)

	addr := net.JoinHostPort(cfg.Host, cfg.Port)
	auth := smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)

	// Port 465 uses implicit TLS; other ports use STARTTLS or plain
	if cfg.Port == "465" || strings.ToLower(cfg.Secure) == "ssl" {
		return sendMailTLS(addr, auth, cfg.Username, []string{to}, msg)
	}

	// Port 587 or others: try STARTTLS
	if strings.ToLower(cfg.Secure) == "tls" || strings.ToLower(cfg.Secure) == "tsl" || cfg.Port == "587" {
		return sendMailStartTLS(addr, auth, cfg.Username, []string{to}, msg)
	}

	// Plain SMTP (no encryption)
	return smtp.SendMail(addr, auth, cfg.Username, []string{to}, msg)
}

// sendMailTLS sends email using implicit TLS (port 465).
func sendMailTLS(addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{
		ServerName: strings.Split(addr, ":")[0],
	})
	if err != nil {
		return fmt.Errorf("连接SMTP服务器失败: %v", err)
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, strings.Split(addr, ":")[0])
	if err != nil {
		return fmt.Errorf("创建SMTP客户端失败: %v", err)
	}
	defer client.Close()

	if err = client.Auth(auth); err != nil {
		return fmt.Errorf("SMTP认证失败: %v", err)
	}
	if err = client.Mail(from); err != nil {
		return fmt.Errorf("设置发件人失败: %v", err)
	}
	for _, addr := range to {
		if err = client.Rcpt(addr); err != nil {
			return fmt.Errorf("设置收件人失败: %v", err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("打开数据写入失败: %v", err)
	}
	if _, err = w.Write(msg); err != nil {
		return fmt.Errorf("写入邮件内容失败: %v", err)
	}
	if err = w.Close(); err != nil {
		return fmt.Errorf("关闭数据写入失败: %v", err)
	}
	return client.Quit()
}

// sendMailStartTLS sends email using STARTTLS (port 587).
func sendMailStartTLS(addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return fmt.Errorf("连接SMTP服务器失败: %v", err)
	}

	client, err := smtp.NewClient(conn, strings.Split(addr, ":")[0])
	if err != nil {
		conn.Close()
		return fmt.Errorf("创建SMTP客户端失败: %v", err)
	}
	defer client.Close()

	// Try STARTTLS
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err = client.StartTLS(&tls.Config{
			ServerName: strings.Split(addr, ":")[0],
		}); err != nil {
			return fmt.Errorf("STARTTLS失败: %v", err)
		}
	}

	if err = client.Auth(auth); err != nil {
		return fmt.Errorf("SMTP认证失败: %v", err)
	}
	if err = client.Mail(from); err != nil {
		return fmt.Errorf("设置发件人失败: %v", err)
	}
	for _, addr := range to {
		if err = client.Rcpt(addr); err != nil {
			return fmt.Errorf("设置收件人失败: %v", err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("打开数据写入失败: %v", err)
	}
	if _, err = w.Write(msg); err != nil {
		return fmt.Errorf("写入邮件内容失败: %v", err)
	}
	if err = w.Close(); err != nil {
		return fmt.Errorf("关闭数据写入失败: %v", err)
	}
	return client.Quit()
}

// buildMessage constructs the email message bytes.
func buildMessage(from, fromEmail, to, subject, body string) []byte {
	headers := make(map[string]string)
	headers["From"] = from
	headers["To"] = to
	headers["Subject"] = subject
	headers["MIME-Version"] = "1.0"
	headers["Content-Type"] = "text/html; charset=UTF-8"
	headers["Content-Transfer-Encoding"] = "8bit"

	var msg strings.Builder
	for k, v := range headers {
		msg.WriteString(fmt.Sprintf("%s: %s\r\n", k, v))
	}
	msg.WriteString("\r\n")
	msg.WriteString(body)

	return []byte(msg.String())
}

package main

// 发信：SMTP，配置 /opt/chuxin-go/mail.json (600, root:www-data)
// {host,port,username,password,from,from_name}；文件缺失时发信禁用。
// 注册邮箱验证码走此通道（admin@cxshare.cv）。

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type mailConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	FromName string `json:"from_name"`
}

func loadMailConfig() (*mailConfig, error) {
	p := envOr("MAIL_CONFIG", "/opt/chuxin-go/mail.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var c mailConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.Host == "" || c.Username == "" || c.Password == "" {
		return nil, fmt.Errorf("mail config incomplete")
	}
	if c.Port == 0 {
		c.Port = 465
	}
	if c.From == "" {
		c.From = c.Username
	}
	if c.FromName == "" {
		c.FromName = "初心小说站"
	}
	return &c, nil
}

func sendMail(to, subject, body string) error {
	c, err := loadMailConfig()
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	tlsCfg := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if c.Port == 465 {
		conn, err = tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second}, "tcp", addr, tlsCfg)
	} else {
		conn, err = net.DialTimeout("tcp", addr, 15*time.Second)
	}
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if c.Port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				return err
			}
		}
	}
	if err := client.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
		return err
	}
	if err := client.Mail(c.From); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	from := (&mail.Address{Name: c.FromName, Address: c.From}).String()
	msg := "From: " + from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: =?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?=\r\n" +
		"Date: " + time.Now().Format(time.RFC1123Z) + "\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" +
		base64.StdEncoding.EncodeToString([]byte(body)) + "\r\n"
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// ---- 注册邮箱验证码（内存，10 分钟有效，60 秒重发间隔）----

type regCode struct {
	code     string
	expiry   time.Time
	lastSent time.Time
	attempts int
}

var (
	regCodeMu sync.Mutex
	regCodes  = map[string]*regCode{}
)

func validEmail(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && strings.Contains(s, "@")
}

func sendRegCode(email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	regCodeMu.Lock()
	if rc, ok := regCodes[email]; ok && time.Since(rc.lastSent) < 60*time.Second {
		regCodeMu.Unlock()
		return fmt.Errorf("发送太频繁，请 60 秒后再试")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		regCodeMu.Unlock()
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	regCodes[email] = &regCode{code: code, expiry: time.Now().Add(10 * time.Minute), lastSent: time.Now()}
	regCodeMu.Unlock()
	body := "您好，您正在注册初心小说站账号。\n\n邮箱验证码：" + code + "\n\n验证码 10 分钟内有效。如果不是您本人操作，请忽略这封邮件。\n\n——初心小说站 book.198918.xyz"
	if err := sendMail(email, "初心小说站注册验证码", body); err != nil {
		regCodeMu.Lock()
		delete(regCodes, email)
		regCodeMu.Unlock()
		return fmt.Errorf("验证码发送失败，请稍后再试")
	}
	return nil
}

func verifyRegCode(email, code string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	regCodeMu.Lock()
	defer regCodeMu.Unlock()
	rc, ok := regCodes[email]
	if !ok || time.Now().After(rc.expiry) {
		delete(regCodes, email)
		return false
	}
	rc.attempts++
	if rc.attempts > 5 {
		delete(regCodes, email)
		return false
	}
	if rc.code != strings.TrimSpace(code) {
		return false
	}
	delete(regCodes, email)
	return true
}

func sendCodePost(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if !validEmail(email) {
		fmt.Fprint(w, `{"ok":false,"msg":"邮箱格式不对"}`)
		return
	}
	var exists int
	if db != nil {
		db.QueryRow("SELECT COUNT(*) FROM ky_user WHERE LOWER(email)=?", email).Scan(&exists)
	}
	if exists > 0 {
		fmt.Fprint(w, `{"ok":false,"msg":"该邮箱已注册"}`)
		return
	}
	if err := sendRegCode(email); err != nil {
		b, _ := json.Marshal(map[string]interface{}{"ok": false, "msg": err.Error()})
		w.Write(b)
		return
	}
	fmt.Fprint(w, `{"ok":true,"msg":"验证码已发送，请查收邮箱"}`)
}

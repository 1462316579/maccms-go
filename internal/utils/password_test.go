package utils

import "testing"

func TestVerifyPasswordBcrypt(t *testing.T) {
	// PHP 生成的 bcrypt 哈希（$2y$ 前缀），对应明文 "admin123"
	phpHash := "$2y$12$0b4Eeq/BqiKcjdwP698w7e3DaJ1ytVx7aIrXk52Nzl2SGsElP5KQm"
	if !VerifyPassword("admin123", phpHash) {
		t.Fatal("bcrypt $2y$ 验证失败：admin123 应匹配 PHP 生成的哈希")
	}
	if VerifyPassword("wrongpwd", phpHash) {
		t.Fatal("bcrypt $2y$ 错误密码不应通过验证")
	}
}

func TestVerifyPasswordGoBcrypt(t *testing.T) {
	hashed, err := HashPassword("admin123")
	if err != nil {
		t.Fatalf("HashPassword 失败: %v", err)
	}
	if !VerifyPassword("admin123", hashed) {
		t.Fatalf("Go 生成 bcrypt 验证失败：hash=%s", hashed)
	}
	if VerifyPassword("wrongpwd", hashed) {
		t.Fatal("错误密码不应通过验证")
	}
}

func TestVerifyPasswordMd5(t *testing.T) {
	md5Hash := Md5Hash("admin123")
	if !VerifyPassword("admin123", md5Hash) {
		t.Fatal("md5 遗留形态验证失败")
	}
	if VerifyPassword("wrongpwd", md5Hash) {
		t.Fatal("错误密码不应通过 md5 验证")
	}
}

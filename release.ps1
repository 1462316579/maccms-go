Set-Location $PSScriptRoot

# Add gh to PATH
$env:Path = "d:\GitHub CLI;$env:Path"

Write-Host "=== Building Linux amd64 ===" -ForegroundColor Cyan
$env:GOOS = "linux"
$env:GOARCH = "amd64"
go build -ldflags="-s -w" -o maccms-go-linux-amd64 .
if ($LASTEXITCODE -ne 0) { Write-Host "Build failed!" -ForegroundColor Red; exit 1 }
Write-Host "  OK: maccms-go-linux-amd64" -ForegroundColor Green

# Reset env
Remove-Item Env:GOOS -ErrorAction SilentlyContinue
Remove-Item Env:GOARCH -ErrorAction SilentlyContinue

# Get file size
$fileSize = (Get-Item "maccms-go-linux-amd64").Length / 1MB
Write-Host "  Size: $([math]::Round($fileSize, 2)) MB" -ForegroundColor Yellow

Write-Host "=== Creating Release ===" -ForegroundColor Cyan

# Delete old release if exists
gh release delete v1.0.0 --yes --repo 1462316579/maccms-go 2>$null
Start-Sleep -Seconds 2

# Create release with binary only
$notes = @"
## v1.0.0

### 下载
- **maccms-go-linux-amd64**: Linux 64位服务器运行包

### 安装方法
```bash
# 下载
wget https://github.com/1462316579/maccms-go/releases/download/v1.0.0/maccms-go-linux-amd64 -O maccms-go

# 添加执行权限
chmod +x maccms-go

# 运行（首次运行会自动创建必要的目录和配置）
./maccms-go
```

### 热更新方法
将新版二进制文件上传到服务器的 `updates/pending/` 目录，后端会自动检测并完成：
1. 替换旧的二进制文件
2. 执行数据库迁移
3. 零停机重启服务

也可以通过后台管理界面的「系统升级」页面上传新版本。

### 功能
- Redis 缓存支持
- 自定义菜单管理
- 反馈系统
- 自动数据库迁移
- Open API 改进
- 后台更新检测已改为从 GitHub Releases 获取
- 支持零停机热更新
"@

gh release create v1.0.0 `
    maccms-go-linux-amd64 `
    --repo 1462316579/maccms-go `
    --title "v1.0.0" `
    --notes $notes

if ($LASTEXITCODE -eq 0) {
    Write-Host "=== Release published! ===" -ForegroundColor Green
    Write-Host "https://github.com/1462316579/maccms-go/releases/tag/v1.0.0" -ForegroundColor Yellow
} else {
    Write-Host "Release creation failed!" -ForegroundColor Red
}

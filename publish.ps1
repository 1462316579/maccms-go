Set-Location $PSScriptRoot

$token = Read-Host "请输入GitHub Token" -AsSecureString
$tokenPlain = [Runtime.InteropServices.Marshal]::PtrToStringAuto([Runtime.InteropServices.Marshal]::SecureStringToBSTR($token))
$headers = @{ "Authorization" = "token $tokenPlain"; "Accept" = "application/vnd.github.v3+json" }

Write-Host "=== Building binaries ===" -ForegroundColor Cyan

# Linux
$env:GOOS = "linux"; $env:GOARCH = "amd64"
go build -ldflags="-s -w" -o maccms-go-linux-amd64 .
Write-Host "  Linux amd64 OK" -ForegroundColor Green

# Windows
$env:GOOS = "windows"; $env:GOARCH = "amd64"
go build -ldflags="-s -w" -o maccms-go-windows-amd64.exe .
Write-Host "  Windows amd64 OK" -ForegroundColor Green

# macOS Intel
$env:GOOS = "darwin"; $env:GOARCH = "amd64"
go build -ldflags="-s -w" -o maccms-go-darwin-amd64 .
Write-Host "  macOS amd64 OK" -ForegroundColor Green

# macOS ARM
$env:GOOS = "darwin"; $env:GOARCH = "arm64"
go build -ldflags="-s -w" -o maccms-go-darwin-arm64 .
Write-Host "  macOS arm64 OK" -ForegroundColor Green

Remove-Item Env:GOOS -ErrorAction SilentlyContinue
Remove-Item Env:GOARCH -ErrorAction SilentlyContinue

Write-Host "`n=== Creating GitHub Release ===" -ForegroundColor Cyan

# Create release
$releaseBody = @{
    tag_name = "v1.0.0"
    target_commitish = "main"
    name = "v1.0.0"
    body = "## v1.0.0`n`n### Download`n- **maccms-go-linux-amd64**: Linux 64-bit server`n- **maccms-go-windows-amd64.exe**: Windows 64-bit`n- **maccms-go-darwin-amd64**: macOS Intel`n- **maccms-go-darwin-arm64**: macOS Apple Silicon`n`n### Features`n- Redis cache support`n- Custom menu management`n- Auto database migration`n- Open API improvements"
} | ConvertTo-Json

$release = Invoke-RestMethod -Uri "https://api.github.com/repos/1462316579/maccms-go/releases" -Method Post -Headers $headers -Body $releaseBody
Write-Host "Release created: $($release.html_url)" -ForegroundColor Green

# Upload assets
$files = @("maccms-go-linux-amd64", "maccms-go-windows-amd64.exe", "maccms-go-darwin-amd64", "maccms-go-darwin-arm64")
foreach ($file in $files) {
    $uploadUrl = "https://uploads.github.com/repos/1462316579/maccms-go/releases/$($release.id)/assets?name=$file"
    $bytes = [System.IO.File]::ReadAllBytes("$PSScriptRoot\$file")
    Invoke-RestMethod -Uri $uploadUrl -Method Post -Headers $headers -ContentType "application/octet-stream" -Body $bytes
    Write-Host "  Uploaded: $file" -ForegroundColor Green
}

Write-Host "`n=== Done! ===" -ForegroundColor Green
Write-Host "Release URL: $($release.html_url)" -ForegroundColor Yellow

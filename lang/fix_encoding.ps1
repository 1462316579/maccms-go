$path = 'd:\Desktop\maccms\maccms-go\lang\ko-kr.go'
$bytes = [System.IO.File]::ReadAllBytes($path)
$first100 = $bytes[0..99]
$hex = ($first100 | ForEach-Object { '{0:X2}' -f $_ }) -join ' '
Write-Host "First 100 bytes hex:"
Write-Host $hex
Write-Host ""
Write-Host "File size: $($bytes.Length) bytes"
# maccms10-go

## 构建

需要 Go 1.25+（已在 go1.27.4 验证）。

```bash
go build ./...
```

## 语言包

`lang/` 下的 Go 语言包由 `tools/convert_lang` 从上游 PHP 语言包生成（生成结果已纳入仓库）：

```bash
go run ./tools/convert_lang -src ../maccms10/application/lang -out ./lang
```

修改上游语言包后重新执行即可；`menu_translations.go` 会随同生成。

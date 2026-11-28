$file = 'd:\Desktop\maccms\maccms-go\lang\pt-pt.go'
$content = [System.IO.File]::ReadAllText($file)

$old = '"yesterday": "Ontem",'
$new = @"
"yesterday": "Ontem",
	"receive/pass_err": "Erro de senha ou interface não ativada",
	"receive/data_empty": "Dados vazios",
	"receive/json_parse_err": "Falha na análise de JSON: {0}",
	"receive/parse_err": "Não foi possível analisar os dados",
	"receive/result": "{0} bem-sucedidos, {1} falharam",
	"receive/empty_name": "Nome vazio",
"@

$content = $content.Replace($old, $new)
[System.IO.File]::WriteAllText($file, $content)
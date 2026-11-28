$file = 'd:\Desktop\maccms\maccms-go\lang\de-de.go'
$content = [System.IO.File]::ReadAllText($file)

$old1 = '"admin/system/configinterface/art_type": "Konvertierung der Artikelklassifizierung",'
$new1 = '"admin/system/configinterface/art_type": "Konvertierung der Artikelklassifizierung",' + "`r`n" + "`t" + '"admin/system/configinterface/drama_type": "Konvertierung der Drama-Klassifizierung",'
$content = $content.Replace($old1, $new1)

$old2 = '"admin/system/configinterface/manga_type": "Manga-Kategorie-Konvertierung",'
$new2 = '"admin/system/configinterface/manga_type": "Manga-Kategorie-Konvertierung",' + "`r`n" + "`t" + '"admin/system/configinterface/mid": "Importmodul-ID",' + "`r`n" + "`t" + '"admin/system/configinterface/mid_tip": "Import-ID 1=Video 2=Roman 8=Schauspieler 9=Rolle 11=Website 12=Manga 13=Drama",'
$content = $content.Replace($old2, $new2)

$old3 = '"admin/system/configinterface/pass_check": "Speichern fehlgeschlagen, aus Sicherheitsgründen muss das Passwort größer oder gleich 16 Zeichen sein!",'
$new3 = '"admin/system/configinterface/pass_check": "Speichern fehlgeschlagen, aus Sicherheitsgründen muss das Passwort größer oder gleich 16 Zeichen sein!",' + "`r`n" + "`t" + '"admin/system/configinterface/pass_reset": "Passwort zurücksetzen",'
$content = $content.Replace($old3, $new3)

$old4 = '"yesterday": "gestern",' + "`r`n" + '}'
$new4 = '"yesterday": "gestern",' + "`r`n" + "`t" + '"receive/pass_err": "Passwortfehler oder Schnittstelle nicht aktiviert",' + "`r`n" + "`t" + '"receive/data_empty": "Daten sind leer",' + "`r`n" + "`t" + '"receive/json_parse_err": "JSON-Analyse fehlgeschlagen: {0}",' + "`r`n" + "`t" + '"receive/parse_err": "Daten können nicht analysiert werden",' + "`r`n" + "`t" + '"receive/result": "{0} erfolgreich, {1} fehlgeschlagen",' + "`r`n" + "`t" + '"receive/empty_name": "Name ist leer",' + "`r`n" + '}'
$content = $content.Replace($old4, $new4)

[System.IO.File]::WriteAllText($file, $content)
Write-Output "Done"
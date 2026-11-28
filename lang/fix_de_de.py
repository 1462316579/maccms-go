import sys

filepath = r'd:\Desktop\maccms\maccms-go\lang\de-de.go'

with open(filepath, 'r', encoding='utf-8') as f:
    content = f.read()

# 1. After art_type, add drama_type
old1 = '"admin/system/configinterface/art_type": "Konvertierung der Artikelklassifizierung",'
new1 = old1 + '\n\t"admin/system/configinterface/drama_type": "Konvertierung der Drama-Klassifizierung",'
content = content.replace(old1, new1)

# 2. After manga_type, add mid and mid_tip
old2 = '"admin/system/configinterface/manga_type": "Manga-Kategorie-Konvertierung",'
new2 = old2 + '\n\t"admin/system/configinterface/mid": "Importmodul-ID",\n\t"admin/system/configinterface/mid_tip": "Import-ID 1=Video 2=Roman 8=Schauspieler 9=Rolle 11=Website 12=Manga 13=Drama",'
content = content.replace(old2, new2)

# 3. After pass_check, add pass_reset
old3 = '"admin/system/configinterface/pass_check": "Speichern fehlgeschlagen, aus Sicherheitsgründen muss das Passwort größer oder gleich 16 Zeichen sein!",'
new3 = old3 + '\n\t"admin/system/configinterface/pass_reset": "Passwort zurücksetzen",'
content = content.replace(old3, new3)

# 4. Before closing }, add receive keys
old4 = '"yesterday": "gestern",\n}'
new4 = '"yesterday": "gestern",\n\t"receive/pass_err": "Passwortfehler oder Schnittstelle nicht aktiviert",\n\t"receive/data_empty": "Daten sind leer",\n\t"receive/json_parse_err": "JSON-Analyse fehlgeschlagen: {0}",\n\t"receive/parse_err": "Daten können nicht analysiert werden",\n\t"receive/result": "{0} erfolgreich, {1} fehlgeschlagen",\n\t"receive/empty_name": "Name ist leer",\n}'
content = content.replace(old4, new4)

with open(filepath, 'w', encoding='utf-8') as f:
    f.write(content)

print('Done')
import sys

filepath = r"d:\Desktop\maccms\maccms-go\lang\fr-fr.go"

with open(filepath, "r", encoding="utf-8") as f:
    content = f.read()

# 1. Remove duplicate drama_type
old = '\t"admin/system/configinterface/drama_type": "Conversion des catégories de drama",\n\t"admin/system/configinterface/drama_type": "Conversion des catégories de drama",'
new = '\t"admin/system/configinterface/drama_type": "Conversion des catégories de drama",'
count = content.count(old)
if count > 0:
    content = content.replace(old, new)
    print(f"Step 1: Removed {count} duplicate drama_type line(s)")
else:
    print("Step 1: No duplicate drama_type found, skipping")

# 2. Add mid and mid_tip after manga_type
old = '\t"admin/system/configinterface/manga_type": "Conversion des catégories de manga",'
new = '\t"admin/system/configinterface/manga_type": "Conversion des catégories de manga",\n\t"admin/system/configinterface/mid": "ID du module d\'import",\n\t"admin/system/configinterface/mid_tip": "ID d\'import 1=Vidéo 2=Roman 8=Acteur 9=Rôle 11=Site web 12=Manga 13=Drama",'
if old in content:
    content = content.replace(old, new)
    print("Step 2: Added mid and mid_tip after manga_type")
else:
    print("Step 2: manga_type not found, skipping")

# 3. Add pass_reset after pass_check
old = '\t"admin/system/configinterface/pass_check": "Échec de l\'enregistrement. Pour des raisons de sécurité, le mot de passe d\'entrée en base de données doit comporter au moins 16 caractères !",'
new = '\t"admin/system/configinterface/pass_check": "Échec de l\'enregistrement. Pour des raisons de sécurité, le mot de passe d\'entrée en base de données doit comporter au moins 16 caractères !",\n\t"admin/system/configinterface/pass_reset": "Réinitialiser le mot de passe",'
if old in content:
    content = content.replace(old, new)
    print("Step 3: Added pass_reset after pass_check")
else:
    print("Step 3: pass_check not found, skipping")

# 4. Add receive keys before closing brace
old = '\t"yesterday": "Hier",\n}'
new = '\t"yesterday": "Hier",\n\t"receive/pass_err": "Erreur de mot de passe ou interface non activée",\n\t"receive/data_empty": "Données vides",\n\t"receive/json_parse_err": "Échec de l\'analyse JSON : {0}",\n\t"receive/parse_err": "Impossible de analyser les données",\n\t"receive/result": "{0} réussis, {1} échoués",\n\t"receive/empty_name": "Nom vide",\n}'
if old in content:
    content = content.replace(old, new)
    print("Step 4: Added receive keys before closing brace")
else:
    print("Step 4: yesterday + closing brace not found, skipping")

with open(filepath, "w", encoding="utf-8") as f:
    f.write(content)

print("Done!")

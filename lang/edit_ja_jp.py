import sys

filepath = r'd:\Desktop\maccms\maccms-go\lang\ja-jp.go'

with open(filepath, 'r', encoding='utf-8') as f:
    content = f.read()

# 1. After art_type, add drama_type
old1 = '\t\"admin/system/configinterface/art_type\": \"記事カテゴリの変換\",'
new1 = '\t\"admin/system/configinterface/art_type\": \"記事カテゴリの変換\",\n\t\"admin/system/configinterface/drama_type\": \"ドラマカテゴリの変換\",'
if old1 in content:
    content = content.replace(old1, new1, 1)
    print('Step 1 done: added drama_type')
else:
    print('Step 1 SKIP: art_type not found')

# 2. After manga_type, add mid and mid_tip
old2 = '\t\"admin/system/configinterface/manga_type\": \"漫画カテゴリの変換\",'
new2 = '\t\"admin/system/configinterface/manga_type\": \"漫画カテゴリの変換\",\n\t\"admin/system/configinterface/mid\": \"インポートモジュールID\",\n\t\"admin/system/configinterface/mid_tip\": \"インポートID 1=動画 2=小説 8=俳優 9=役割 11=ウェブサイト 12=漫画 13=ドラマ\",'
if old2 in content:
    content = content.replace(old2, new2, 1)
    print('Step 2 done: added mid and mid_tip')
else:
    print('Step 2 SKIP: manga_type not found')

# 3. After pass_check, add pass_reset
old3 = '\t\"admin/system/configinterface/pass_check\": \"保存に失敗しました。セキュリティ上の理由から、ライブラリパスワードは16桁以上にする必要があります!\",'
new3 = '\t\"admin/system/configinterface/pass_check\": \"保存に失敗しました。セキュリティ上の理由から、ライブラリパスワードは16桁以上にする必要があります!\",\n\t\"admin/system/configinterface/pass_reset\": \"パスワードリセット\",'
if old3 in content:
    content = content.replace(old3, new3, 1)
    print('Step 3 done: added pass_reset')
else:
    print('Step 3 SKIP: pass_check not found')

# 4. Before closing }, add receive keys
old4 = '\t\"yesterday\": \"昨日\",\n}'
new4 = '\t\"yesterday\": \"昨日\",\n\t\"receive/pass_err\": \"パスワードエラーまたはインターフェースが有効ではありません\",\n\t\"receive/data_empty\": \"データが空です\",\n\t\"receive/json_parse_err\": \"JSON解析に失敗しました: {0}\",\n\t\"receive/parse_err\": \"データを解析できません\",\n\t\"receive/result\": \"{0}件成功、{1}件失敗\",\n\t\"receive/empty_name\": \"名前が空です\",\n}'
if old4 in content:
    content = content.replace(old4, new4, 1)
    print('Step 4 done: added receive keys')
else:
    print('Step 4 SKIP: yesterday + closing brace not found')

with open(filepath, 'w', encoding='utf-8') as f:
    f.write(content)

print('All done.')

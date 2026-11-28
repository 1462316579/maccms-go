import re

path = r'd:\Desktop\maccms\maccms-go\lang\ko-kr.go'
with open(path, 'rb') as f:
    data = f.read()

count = 0
unique = 0
multi = 0
none = 0
i = 0
while i < len(data) - 2:
    xx = data[i]
    yy = data[i + 1]
    zz = data[i + 2]
    if 0xea <= xx <= 0xed and 0x80 <= yy <= 0xbf and zz == 0x3f:
        count += 1
        valid = []
        for tb in range(0x80, 0xc0):
            cp = ((xx - 0xe0) << 12) | ((yy - 0x80) << 6) | (tb - 0x80)
            if 0xac00 <= cp <= 0xd7a3:
                valid.append(tb)
        if len(valid) == 1:
            unique += 1
        elif len(valid) > 1:
            multi += 1
        else:
            none += 1
    i += 1

print(f'Hangul corruptions: {count}')
print(f'Unique fixable: {unique}')
print(f'Multi fixable: {multi}')
print(f'Not fixable: {none}')
import os

path = r'd:\Desktop\maccms\maccms-go\lang\ko-kr.go'

with open(path, 'rb') as f:
    data = f.read()

# Check if it's UTF-16
if data[:2] == b'\xff\xfe':
    print("File is UTF-16 LE with BOM")
    text = data.decode('utf-16-le')
elif data[:2] == b'\xfe\xff':
    print("File is UTF-16 BE with BOM")
    text = data.decode('utf-16-be')
elif data[:3] == b'\xef\xbb\xbf':
    print("File is UTF-8 with BOM")
    text = data.decode('utf-8')
else:
    # Try UTF-8 first
    try:
        text = data.decode('utf-8')
        print("File is valid UTF-8")
    except:
        try:
            text = data.decode('utf-16')
            print("File is UTF-16")
        except:
            try:
                text = data.decode('cp949')
                print("File is CP949 (Korean)")
            except:
                print("Could not detect encoding")
                # Show first 200 bytes as hex
                print("First 200 bytes hex:")
                print(data[:200].hex())
                exit(1)

# Check if Korean characters are readable
if '문자' in text:
    print("Korean characters found! File content is salvageable.")
else:
    print("Korean characters NOT found. Content may be lost.")
    # Show first 300 chars
    print("First 300 chars:")
    print(repr(text[:300]))
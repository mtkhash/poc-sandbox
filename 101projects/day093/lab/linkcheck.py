# Markdown の相対リンクの先があるかを数える。壊れた物を「ファイル -> 先」で出す
import os, re, subprocess, sys, urllib.parse
root = sys.argv[1]; os.chdir(root)
files = subprocess.run(['git', 'ls-files', '*.md'], capture_output=True, text=True).stdout.split()
pat = re.compile(r'\]\(([^)\s]+)(?:\s+"[^"]*")?\)')
total = 0; broken = []
for f in files:
    if '/node_modules/' in f: continue
    text = open(f, encoding='utf-8', errors='ignore').read()
    text = re.sub(r'```.*?```', '', text, flags=re.S)
    for t in pat.findall(text):
        if re.match(r'^[a-z][a-z0-9+.-]*:', t) or t.startswith('#') or t.startswith('<'): continue
        p = urllib.parse.unquote(t.split('#')[0])
        if not p: continue
        total += 1
        tgt = os.path.normpath(os.path.join(os.path.dirname(f), p)) if not p.startswith('/') else p.lstrip('/')
        if not os.path.exists(tgt): broken.append(f'{f} -> {t}')
print('相対リンク', total, '壊れた', len(broken))
open(sys.argv[2], 'w').write('\n'.join(sorted(broken)) + '\n')

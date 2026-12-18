# day54 ステップ6: Mailpit に届いたメールを、受け取る側の目で SPF・DKIM・DMARC を判定する。
# DNS は手元の CoreDNS（dns）だけを引く。docker compose run --rm mailcheck sh -c "pip -q install dkimpy dnspython && python step6-mail.py"
# SPF は ip4 と all だけを見る最小の判定。DMARC は緩い揃え（adkim=r・aspf=r。組織のドメイン＝最後の2つのラベル）
import email.utils, ipaddress, json, re, socket, urllib.request

import dkim
import dns.resolver

res = dns.resolver.Resolver(configure=False)
res.nameservers = [socket.gethostbyname('dns')]


def txt(name):
    try:
        return [b''.join(r.strings).decode() for r in res.resolve(name, 'TXT')]
    except Exception:
        return []


def dnsfunc(name, timeout=5):   # dkimpy が公開鍵を引く時に使う
    t = txt(name.decode().rstrip('.'))
    return t[0].encode() if t else b''


def org(domain):
    return '.'.join(domain.lower().split('.')[-2:])


def spf(ip, domain):
    rec = next((t for t in txt(domain) if t.startswith('v=spf1')), None)
    if not rec:
        return 'none'
    for term in rec.split()[1:]:
        if term.startswith('ip4:') and ipaddress.ip_address(ip) in ipaddress.ip_network(term[4:], strict=False):
            return 'pass'
        if term.endswith('all'):
            return {'-': 'fail', '~': 'softfail', '?': 'neutral'}.get(term[0], 'pass')
    return 'neutral'


def get(path):
    return urllib.request.urlopen(f'http://mailpit:8025{path}').read()


msgs = json.loads(get('/api/v1/messages?limit=100'))['messages']
print('件名 | From | Return-Path | 送った IP | SPF | DKIM | DMARC の方針 | DMARC')
for m in reversed(msgs):
    raw = get(f"/api/v1/message/{m['ID']}/raw")
    head = raw.split(b'\r\n\r\n', 1)[0].decode(errors='replace')
    rp = re.search(r'^Return-Path: <([^>]*)>', head, re.M)
    rp = rp.group(1) if rp else ''
    # 接続元は括弧の中。nodemailer は HELO で [127.0.0.1] と名乗るので、最初の [ ] を読むと間違える
    ip = re.search(r'^Received: from [^(]*\([^)]*\[([0-9.]+)\]\)', head, re.M | re.S)
    ip = ip.group(1) if ip else '0.0.0.0'
    frm = email.utils.parseaddr(re.search(r'^From: (.*)$', head, re.M).group(1))[1]
    fdom = frm.split('@')[-1]
    s = spf(ip, rp.split('@')[-1]) if rp else 'none'
    d = re.search(r'^DKIM-Signature:.*?\bd=([^;\s]+)', head, re.M | re.S)
    dk = ('pass' if dkim.verify(raw, dnsfunc=dnsfunc) else 'fail') if d else 'none'
    ddom = d.group(1) if d else ''
    policy = next((t for t in txt(f'_dmarc.{org(fdom)}') if t.startswith('v=DMARC1')), None)
    p = re.search(r'p=(\w+)', policy).group(1) if policy else 'なし'
    aligned = (dk == 'pass' and org(ddom) == org(fdom)) or (s == 'pass' and org(rp.split('@')[-1]) == org(fdom))
    dm = 'pass' if aligned else ('fail' if policy else 'none')
    subj = m['Subject'][:16]
    print(f"{subj} | {frm} | {rp} | {ip} | {s} | {dk}{'（d=' + ddom + '）' if ddom else ''} | {p} | {dm}{' → 届かない' if dm == 'fail' and p == 'reject' else ''}")

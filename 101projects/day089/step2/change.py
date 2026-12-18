import sys,os,re
v,root=sys.argv[1],sys.argv[2]; os.chdir(root)
def sub(p,*rs):
    s=open(p).read()
    for a,b in rs:
        assert a in s,(p,a); s=s.replace(a,b)
    open(p,'w').write(s)
C='api/internal/social/internal/core/';A='api/internal/social/internal/adapter/'
imp='	"sns-api/internal/social/internal/core/'
# 共通: 仕様・DB
sub('openapi.yaml',('        isPrivate:\n          type: boolean\n',"        isPrivate:\n          type: boolean\n        privacy:\n          $ref: '#/components/schemas/Privacy'\n"),
 ('    FollowStatus:\n      type: string\n',"    Privacy:\n      type: string\n      enum: [public, approval, closed]\n      description: 公開・承認制・誰からもフォローを受け付けない\n    FollowStatus:\n      type: string\n"))
open('db/migrations/025_privacy.sql','w').write("""-- 鍵の設定を3段階にする（public・approval・closed）。is_private は privacy から計算する列に替える
ALTER TABLE users ADD COLUMN privacy text NOT NULL DEFAULT 'public' CHECK (privacy IN ('public', 'approval', 'closed'));
UPDATE users SET privacy = 'approval' WHERE is_private;
ALTER TABLE users DROP COLUMN is_private;
ALTER TABLE users ADD COLUMN is_private boolean NOT NULL GENERATED ALWAYS AS (privacy <> 'public') STORED;
GRANT SELECT (is_private) ON users TO sns_account, sns_social;
GRANT SELECT (privacy), UPDATE (privacy) ON users TO sns_social;
""")
for m in ('social','account'):
    sub(f'api/internal/{m}/internal/adapter/pg/pg_test.go',('password_hash, is_private, email) VALUES ($1, $1, \'x\', $2, $3)',"password_hash, privacy, email) VALUES ($1, $1, 'x', CASE WHEN $2 THEN 'approval' ELSE 'public' END, $3)"))
P='user' if v=='A' else 'relation'
T='Privacy' if v=='A' else 'relation.Privacy'
consts='''// Privacy は、フォローの受け方
type Privacy string

const (
	Public   Privacy = "public"
	Approval Privacy = "approval" // 承認制
	Closed   Privacy = "closed"   // 誰からも受け付けない
)

'''
# core/user
sub(C+'user/user.go',('	IsPrivate   bool\n',f'	Privacy     {T}\n'),('	IsPrivate   *bool\n',f'	Privacy     *{T}\n'),('	IsPrivate                                bool\n',f'	Privacy                                  {T}\n'))
if v=='A':
    sub(C+'user/user.go',('type Me struct {',consts+'type Me struct {'),('if !u.IsPrivate {','if u.Privacy == Public {'))
    sub(C+'follow/follow.go',('	ErrSelf     = errors.New("cannot follow yourself")\n','	ErrSelf     = errors.New("cannot follow yourself")\n	ErrClosed   = errors.New("closed")\n'),
     ('private bool, err error','privacy user.Privacy, err error'),('id, private, err','id, privacy, err'),
     ('	status := Accepted\n	if private {\n		status = Pending\n	}\n','	status := Accepted\n	switch privacy {\n	case user.Closed:\n		return "", ErrClosed\n	case user.Approval:\n		status = Pending\n	}\n'),
     ('	"sns-api/internal/shared/caller"\n','	"sns-api/internal/shared/caller"\n'+imp+'user"\n'))
    sub(C+'follow/follow_test.go',(imp+'follow"\n',imp+'follow"\n'+imp+'user"\n'),('private map[string]bool','privacy map[string]user.Privacy'),('private: map[string]bool{}','privacy: map[string]user.Privacy{}'),
     ('private bool) caller','p user.Privacy) caller'),('f.private[name] = private','f.privacy[name] = p'),('(uuid.UUID, bool, error)','(uuid.UUID, user.Privacy, error)'),('uuid.Nil, false,','uuid.Nil, "",'),('f.private[name]','f.privacy[name]'))
    sub(A+'pg/follow.go',('(uuid.UUID, bool, error)','(uuid.UUID, user.Privacy, error)'),('var private bool','var privacy user.Privacy'),('SELECT id, is_private','SELECT id, privacy'),('&private','&privacy'),('uuid.Nil, false,','uuid.Nil, "",'),('return id, private','return id, privacy'),
     (imp+'follow"\n',imp+'follow"\n'+imp+'user"\n'))
    E_='follow.ErrClosed'; q='user.'
else:
    sub(C+'user/user.go',('Private: u.IsPrivate','Privacy: u.Privacy'))
    sub(C+'relation/relation.go',('var ErrSelf = errors.New("cannot follow yourself")\n','var (\n	ErrSelf   = errors.New("cannot follow yourself")\n	ErrClosed = errors.New("closed")\n)\n\n'+consts.rstrip()+'\n'),
     ('	ID      uuid.UUID\n	Private bool\n','	ID      uuid.UUID\n	Privacy Privacy\n'),
     ('	if a.Private {\n		return Pending, nil\n	}\n	return Accepted, nil','	switch a.Privacy {\n	case Closed:\n		return "", ErrClosed\n	case Approval:\n		return Pending, nil\n	}\n	return Accepted, nil'),
     ('return a.Private }','return a.Privacy != Public }'))
    sub(C+'relation/relation_test.go',('Account{ID: bob}','Account{ID: bob, Privacy: relation.Public}'),('Private: true','Privacy: relation.Approval'),
     ('		{"自分"','		{"受け付けない", relation.Account{ID: bob, Privacy: relation.Closed}, alice, "", relation.ErrClosed, true},\n		{"自分"'))
    sub(C+'follow/follow_test.go',('private map[string]bool','privacy map[string]relation.Privacy'),('private: map[string]bool{}','privacy: map[string]relation.Privacy{}'),
     ('private bool) caller','p relation.Privacy) caller'),('f.private[name] = private','f.privacy[name] = p'),('Private: f.private[name]','Privacy: f.privacy[name]'))
    sub(A+'pg/follow.go',('SELECT id, is_private','SELECT id, privacy'),('&a.Private','&a.Privacy'))
    E_='relation.ErrClosed'; q='relation.'
p=C+'follow/follow_test.go'; s=open(p).read()
s=re.sub(r'f\.add\("(\w+)", (true|false)\)',lambda m:f'f.add("{m[1]}", {q}{"Approval" if m[2]=="true" else "Public"})',s)
if v=='A': s+='''
func TestClosedAccountRefusesFollow(t *testing.T) {
	f, s, _ := setup()
	alice := f.add("alice", user.Public)
	f.add("bob", user.Closed)
	if _, err := s.Follow(ctx, alice, "bob"); !errors.Is(err, follow.ErrClosed) || len(f.edges) != 0 {
		t.Fatalf("受け付けない: %v %v", err, f.edges)
	}
}
'''
open(p,'w').write(s)
# user のテスト
p=C+'user/user_test.go'
sub(p,('in.IsPrivate','in.Privacy'),('m.IsPrivate','m.Privacy'),('private bool','p '+q+'Privacy'),('IsPrivate: private','Privacy: p'),('setup(true)',f'setup({q}Approval)'),('setup(false)',f'setup({q}Public)'),('off := false',f'off := {q}Public'),('IsPrivate: &off','Privacy: &off'))
if v=='B': sub(p,(imp+'user"\n',imp+'relation"\n'+imp+'user"\n'))
s=open(p).read()+f'''
func TestClosingKeepsPendingFollowers(t *testing.T) {{
	f, s, _, me := setup({q}Approval)
	closed := {q}Closed
	s.Update(ctx, me, user.Update{{Privacy: &closed}})
	if f.accepted != 0 {{
		t.Fatalf("承認した回数: %d", f.accepted)
	}}
}}
'''
open(p,'w').write(s)
# adapter
sub(A+'pg/user.go',('bio_enc, is_private, created_at','bio_enc, privacy, created_at'),('&u.IsPrivate','&u.Privacy'),('u.bio_enc, u.is_private,','u.bio_enc, u.privacy,'),('&p.IsPrivate','&p.Privacy'),('is_private = COALESCE($4, is_private)','privacy = COALESCE($4, privacy)'),('in.IsPrivate','in.Privacy'))
sub(A+'pg/pg_test.go',('off := false',f'off := {q}Public'),('IsPrivate: &off','Privacy: &off'))
if v=='B': sub(A+'pg/pg_test.go',(imp+'post"\n',imp+'post"\n'+imp+'relation"\n'))
h=A+'httpapi/user.go'
sub(h,('IsPrivate: u.IsPrivate,',f'IsPrivate: u.Privacy != {q}Public, Privacy: new(oapi.Privacy(u.Privacy)),'),('IsPrivate: p.IsPrivate,',f'IsPrivate: p.Privacy != {q}Public, Privacy: new(oapi.Privacy(p.Privacy)),'),('IsPrivate: req.Body.IsPrivate','Privacy: privacyOf(req.Body)'))
if v=='B': sub(h,(imp+'user"\n',imp+'relation"\n'+imp+'user"\n'))
s=open(h).read()+f'''
// privacyOf は、送られた鍵の設定。privacy がなければ、前からある isPrivate を読み替える
func privacyOf(b *oapi.UpdateMeJSONRequestBody) *{q}Privacy {{
	switch {{
	case b.Privacy != nil:
		return new({q}Privacy(*b.Privacy))
	case b.IsPrivate == nil:
		return nil
	case *b.IsPrivate:
		return new({q}Approval)
	}}
	return new({q}Public)
}}
'''
open(h,'w').write(s)
h=A+'httpapi/follow.go'; s=open(h).read()
i=s.index('	case err != nil:'); s=s[:i]+f'	case errors.Is(err, {E_}):\n		return oapi.Follow403ApplicationProblemPlusJSONResponse{{ForbiddenApplicationProblemPlusJSONResponse: forbidden("この人はフォローを受け付けていません")}}, nil\n'+s[i:]
open(h,'w').write(s)

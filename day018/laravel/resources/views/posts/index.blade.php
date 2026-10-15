{{-- day17 の bbs.php の下半分。{{ }} は htmlspecialchars を通してから出す（day16/17 の h() に当たる） --}}
<!DOCTYPE html>
<html lang="ja">
<head><meta charset="UTF-8"><title>Laravel掲示板</title></head>
<body>
<h1>Laravel掲示板</h1>
<hr>
@foreach ($posts as $p)
<div id="post-{{ $p->id }}">
{{-- created_at は Eloquent が日時のオブジェクト（Carbon）にして渡す。保存はUTC、表示で日本時間にする（day17 の jst() に当たる） --}}
<p><b>{{ $p->name }}</b>　{{ $p->created_at->timezone('Asia/Tokyo')->format('Y-m-d H:i:s') }}　No.{{ $p->id }}</p>
{{-- nl2br は <br> を足すので、先に e()（エスケープ）してから。{!! !!} はエスケープしないで出す --}}
<p>{!! nl2br(e($p->body)) !!}</p>
</div>
<hr>
@endforeach
</body>
</html>

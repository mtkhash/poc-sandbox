{{-- day17 の bbs.php の下半分。{{ }} は e()（htmlspecialchars）を通してから出す（day16/17 の h() に当たる） --}}
<!DOCTYPE html>
<html lang="ja">
<head><meta charset="UTF-8"><title>Laravel掲示板</title></head>
<body>
<h1>Laravel掲示板</h1>
{{-- 検証で弾かれた時のエラー。validate() がセッションに入れ、ShareErrorsFromSession が $errors として全ビューに渡す --}}
@if ($errors->any())
<ul>
@foreach ($errors->all() as $message)
<li>{{ $message }}</li>
@endforeach
</ul>
@endif
<form method="post" action="{{ route('posts.store') }}">
  @csrf {{-- <input type="hidden" name="_token" value="セッションの _token"> になる --}}
  {{-- old() は、弾かれた時にセッションに残した入力。name[]=x のように配列で送られると配列が残り、
       {{ }}（htmlspecialchars）が TypeError で 500 になるので、文字列の時だけ出す（day17 の form_string() と同じ考え方） --}}
  <p>名前 <input name="name" maxlength="30" value="{{ is_string($old = old('name')) ? $old : '' }}"></p>
  <p><textarea name="body" rows="4" cols="60" maxlength="500">{{ is_string($old = old('body')) ? $old : '' }}</textarea></p>
  <p>削除キー <input name="delete_key" type="password" maxlength="16"> <button type="submit">投稿する</button></p>
</form>
<hr>
<p>新しい順に20件ずつ表示　<a href="{{ route('posts.index') }}">最新へ</a></p>
@foreach ($posts as $p)
<div id="post-{{ $p->id }}">
{{-- created_at は Eloquent が日時のオブジェクト（Carbon）にして渡す。保存はUTC、表示で日本時間にする（day17 の jst() に当たる） --}}
<p><b>{{ $p->name }}</b>　{{ $p->created_at->timezone('Asia/Tokyo')->format('Y-m-d H:i:s') }}　No.{{ $p->id }}</p>
{{-- nl2br は <br> を足すので、先に e()（エスケープ）してから。{!! !!} はエスケープしないで出す --}}
<p>{!! nl2br(e($p->body)) !!}</p>
</div>
<hr>
@endforeach
@if ($posts->hasMorePages())
<p><a href="{{ $posts->nextPageUrl() }}">古い投稿へ</a></p>
@endif
<form method="post" action="{{ route('posts.destroy') }}">
  @csrf
  @method('DELETE') {{-- <input type="hidden" name="_method" value="DELETE"> になる --}}
  <p>記事No. <input name="id" size="5"> 削除キー <input name="delete_key" type="password" maxlength="16"> <button type="submit">削除する</button></p>
</form>
</body>
</html>

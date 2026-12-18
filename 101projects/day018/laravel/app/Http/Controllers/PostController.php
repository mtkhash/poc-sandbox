<?php

namespace App\Http\Controllers;

use App\Models\Post;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Hash;
use Illuminate\View\View;

class PostController extends Controller
{
    private const MAX_BODY_BYTES = 10_000;

    // 一覧。20件ずつ、キーセットページング（day17 の ?before=ID と同じく「このIDより古い」で次を読む）
    public function index(Request $request): View
    {
        // ?cursor= は {"id":33,...} を base64 にしただけ（署名なし）。JSON でなければ Laravel が無視して最新を出すが、
        // id のない JSON だと UnexpectedValueException で 500 になる。day17 と同じく、おかしな値は無視して最新を出す。
        // cursorPaginate に null を渡しても「なし」にはならず、リクエストから読み直すので、リクエストから消す
        $c = json_decode(base64_decode(strtr((string) $request->query('cursor'), '-_', '+/')), true);
        if (! is_int($c['id'] ?? null)) {
            $request->query->remove('cursor');
        }

        $posts = Post::select(['id', 'name', 'body', 'created_at'])   // 既定の select * だと delete_key_hash まで読む
            ->orderByDesc('id')
            ->cursorPaginate(20);

        return view('posts.index', ['posts' => $posts]);
    }

    public function store(Request $request): RedirectResponse
    {
        // 掲示板の上限（day17 と同じ 10KB）。Laravel の ValidatePostSize は php.ini の post_max_size（8M）しか見ない
        abort_if((int) $request->header('Content-Length') > self::MAX_BODY_BYTES, 413, '本文が大きすぎます');
        // Laravel は UTF-8 として正しいかを確かめない。そのまま保存すると MySQL が 1366 エラーで 500 になる（day17 と同じ確かめ方）
        abort_unless(mb_check_encoding($request->all(), 'UTF-8'), 400, '文字コードが正しくありません');

        // 通らなければ、ここで前のページへリダイレクトし（302）、エラーと入力をセッションに入れて次の表示で出す。
        // 空白は TrimStrings が取り（全角も）、空は ConvertEmptyStringsToNull が null にした後の値を調べる
        $v = $request->validate([
            'name'       => ['nullable', 'string', 'max:30'],   // string の max は mb_strlen（文字数）
            'body'       => ['required', 'string', 'max:500'],
            'delete_key' => ['nullable', 'string', 'max:16'],
        ], [
            'body.required' => '本文を入れてください',
            'body.max'      => '本文は500文字以内にしてください',
            'name.max'      => '名前は30文字以内にしてください',
            'string'        => '文字で入れてください',   // name[]=x のような配列。メッセージを書かないと英語の既定文になる
        ]);

        $post = Post::create([
            'name'            => $v['name'] ?? '名無しさん',                     // 空は '' ではなく null で来る
            'body'            => str_replace(["\r\n", "\r"], "\n", $v['body']),  // CRLF を LF に（day17 と同じ）
            // 削除キーが空なら '' を入れ、消せない投稿にする（Hash::check は空のハッシュに必ず false）
            'delete_key_hash' => isset($v['delete_key']) ? Hash::make($v['delete_key']) : '',
        ]);

        // Post/Redirect/Get。day17 と同じく 303（Laravel の既定は 302）
        return to_route('posts.index', status: 303)->withFragment("post-{$post->id}");
    }

    public function destroy(Request $request): RedirectResponse
    {
        $v = $request->validate(['id' => ['required', 'integer', 'min:1']], [
            'id.*' => '記事No.を数字で入れてください',
        ]);

        $post = Post::find($v['id']);
        // 「投稿がない」と「削除キーが違う」は言い分けない（day17 と同じ）
        if (! $post || ! Hash::check((string) $request->input('delete_key'), $post->delete_key_hash)) {
            return back()->withErrors(['delete' => '記事No.か削除キーが違います']);
        }
        $post->delete();

        return to_route('posts.index', status: 303);
    }
}

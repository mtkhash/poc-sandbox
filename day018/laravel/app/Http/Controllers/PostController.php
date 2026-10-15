<?php

namespace App\Http\Controllers;

use App\Models\Post;
use Illuminate\View\View;

class PostController extends Controller
{
    // 一覧。day17 の bbs.php の「SELECT ... ORDER BY id DESC LIMIT 20」と、下半分の HTML に当たる
    public function index(): View
    {
        $posts = Post::orderByDesc('id')->limit(20)->get();

        // resources/views/posts/index.blade.php に $posts を渡して HTML にする
        return view('posts.index', ['posts' => $posts]);
    }
}

<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Model;

// クラス名 Post から、テーブル名 posts・主キー id・created_at/updated_at があること、を規約で決める（どこにも書いていない）
class Post extends Model
{
    // Post::create([...]) で入れてよい列（一括代入）。ここにない列を create に渡すと例外になる
    protected $fillable = ['name', 'body', 'delete_key_hash'];
}

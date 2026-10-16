<?php

namespace Database\Seeders;

use App\Models\Post;
use Illuminate\Database\Seeder;

// 確かめ用の投稿を入れる（php artisan db:seed --class=PostSeeder）。3件目はテンプレートのエスケープを見る用
class PostSeeder extends Seeder
{
    public function run(): void
    {
        foreach ([
            ['名無しさん', 'はじめての投稿'],
            ['たかはし', "改行の\nある本文"],
            ['<b>太字</b>', '<script>alert("xss")</script>'],
        ] as [$name, $body]) {
            $post = new Post();
            $post->name = $name;
            $post->body = $body;
            $post->delete_key_hash = '';
            $post->save();
        }
    }
}

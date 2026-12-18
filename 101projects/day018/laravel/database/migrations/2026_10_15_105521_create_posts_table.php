<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

// day17 の db/init/01_schema.sql の CREATE TABLE を、PHP で書いたもの。
// artisan migrate がこのファイルを実行し、実行済みかどうかは migrations テーブルに記録する
return new class extends Migration
{
    public function up(): void
    {
        Schema::create('posts', function (Blueprint $table) {
            $table->id();                              // BIGINT UNSIGNED AUTO_INCREMENT の主キー（day17 は INT UNSIGNED）
            $table->string('name', 30);                // VARCHAR(30)
            $table->string('body', 500);               // VARCHAR(500)
            $table->string('delete_key_hash');         // VARCHAR(255)。password_hash の結果（ステップ2）
            $table->timestamps();                      // created_at と updated_at。保存の時に Eloquent が自動で入れる
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('posts');
    }
};

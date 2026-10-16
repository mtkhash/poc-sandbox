<?php

use App\Http\Controllers\PostController;
use Illuminate\Support\Facades\Route;

// day17 では bbs.php 1つが GET/POST と action=delete を if で分けていた。ここではメソッドと URI で分ける
Route::get('/', [PostController::class, 'index'])->name('posts.index');
Route::post('/posts', [PostController::class, 'store'])->name('posts.store');
// HTML のフォームは GET/POST しか送れない。@method('DELETE') が足す _method=DELETE を、Kernel が DELETE として扱う
Route::delete('/posts', [PostController::class, 'destroy'])->name('posts.destroy');

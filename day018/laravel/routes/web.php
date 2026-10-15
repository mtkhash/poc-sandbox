<?php

use App\Http\Controllers\PostController;
use Illuminate\Support\Facades\Route;

// GET / を PostController の index に。day17 では nginx の try_files と bbs.php のファイル名が URL を決めていた
Route::get('/', [PostController::class, 'index']);

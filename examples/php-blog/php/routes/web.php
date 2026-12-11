<?php

use App\Models\Post;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Route;
use Inertia\Inertia;

Route::get('/', fn () => redirect('/posts'));

Route::middleware('guest')->group(function () {
    Route::get('/login', fn () => Inertia::render('Auth/Login'))->name('login');

    Route::post('/login', function (Request $request) {
        $credentials = $request->validate([
            'email' => ['required', 'email'],
            'password' => ['required'],
        ]);

        if (! Auth::attempt($credentials)) {
            return back()->withErrors(['email' => 'These credentials do not match our records.']);
        }

        $request->session()->regenerate();

        return redirect('/posts');
    });
});

Route::middleware('auth')->group(function () {
    Route::get('/posts', fn () => Inertia::render('Posts/Index', [
        'posts' => Post::orderBy('id')->get(),
    ]));

    Route::post('/posts', function (Request $request) {
        $data = $request->validate([
            'title' => ['required', 'max:160'],
            'body' => ['required'],
        ]);

        Post::create([...$data, 'user_id' => $request->user()->id]);

        return redirect('/posts');
    });
});

Route::get('/api/posts', fn () => ['data' => Post::orderBy('id')->get()]);

<?php

namespace Database\Seeders;

use App\Models\Post;
use App\Models\User;
use Illuminate\Database\Seeder;
use Illuminate\Support\Facades\Hash;

class DatabaseSeeder extends Seeder
{
    public function run(): void
    {
        $admin = User::create([
            'name' => 'Admin',
            'email' => 'admin@example.com',
            'password' => Hash::make('password'),
        ]);

        Post::create(['user_id' => $admin->id, 'title' => 'First post', 'body' => 'Merhaba dünya.']);
        Post::create(['user_id' => $admin->id, 'title' => 'Second post', 'body' => 'Laravel Go ile taşındı.']);
    }
}

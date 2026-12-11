import { useForm } from '@inertiajs/react';

interface Post {
    id: number;
    title: string;
    body: string;
    created_at: string;
}

export default function Index({ posts }: { posts: Post[] }) {
    const form = useForm({ title: '', body: '' });

    return (
        <main className="mx-auto max-w-2xl p-8">
            <h1 className="mb-6 text-2xl font-semibold">Posts</h1>

            <form
                className="mb-8 flex flex-col gap-3"
                onSubmit={(e) => {
                    e.preventDefault();
                    form.post('/posts', { onSuccess: () => form.reset() });
                }}
            >
                <input
                    className="rounded border p-2"
                    placeholder="Title"
                    value={form.data.title}
                    onChange={(e) => form.setData('title', e.target.value)}
                />
                {form.errors.title && <p className="text-sm text-red-600">{form.errors.title}</p>}
                <textarea
                    className="rounded border p-2"
                    placeholder="Body"
                    value={form.data.body}
                    onChange={(e) => form.setData('body', e.target.value)}
                />
                {form.errors.body && <p className="text-sm text-red-600">{form.errors.body}</p>}
                <button className="self-start rounded bg-black px-4 py-2 text-white" disabled={form.processing}>
                    Publish
                </button>
            </form>

            <ul className="flex flex-col gap-4">
                {posts.map((post) => (
                    <li key={post.id}>
                        <h2 className="font-semibold">{post.title}</h2>
                        <p>{post.body}</p>
                    </li>
                ))}
            </ul>
        </main>
    );
}

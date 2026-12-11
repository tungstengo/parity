import { useForm } from '@inertiajs/react';

export default function Login() {
    const form = useForm({ email: '', password: '' });

    return (
        <main className="mx-auto max-w-sm p-8">
            <h1 className="mb-6 text-2xl font-semibold">Log in</h1>
            <form
                className="flex flex-col gap-3"
                onSubmit={(e) => {
                    e.preventDefault();
                    form.post('/login');
                }}
            >
                <input
                    className="rounded border p-2"
                    type="email"
                    placeholder="Email"
                    value={form.data.email}
                    onChange={(e) => form.setData('email', e.target.value)}
                />
                {form.errors.email && <p className="text-sm text-red-600">{form.errors.email}</p>}
                <input
                    className="rounded border p-2"
                    type="password"
                    placeholder="Password"
                    value={form.data.password}
                    onChange={(e) => form.setData('password', e.target.value)}
                />
                <button className="rounded bg-black p-2 text-white" disabled={form.processing}>
                    Log in
                </button>
            </form>
        </main>
    );
}

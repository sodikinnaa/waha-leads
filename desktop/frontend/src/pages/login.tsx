import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input, Label } from "@/components/ui/input";
import { api, errorText, isMock, isWeb } from "@/lib/api";
import { brandName } from "@/lib/brand";

export function LoginPage({ onLogin, notice }: { onLogin: () => void; notice?: string }) {
  const [baseUrl, setBaseUrl] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    api.GetSettings().then((s) => {
      setBaseUrl((v) => v || s.baseUrl || "");
      setUsername((v) => v || s.username || "admin");
    });
  }, []);

  return (
    <div className="flex h-full items-center justify-center">
      <form
        className="w-[340px]"
        onSubmit={async (e) => {
          e.preventDefault();
          setLoading(true);
          setError("");
          try {
            await api.Login(baseUrl, username, password);
            setPassword("");
            onLogin();
          } catch (err) {
            setError(errorText(err));
          } finally {
            setLoading(false);
          }
        }}
      >
        <div className="mb-6">
          <div className="text-sm font-semibold tracking-[0.08em] text-accent uppercase">{brandName}</div>
          <h1 className="mt-1 text-xl font-semibold">Masuk ke admin leads</h1>
        </div>
        {notice && <p className="mb-4 rounded-md bg-warn-soft px-3 py-2 text-warn">{notice}</p>}
        <div className="space-y-3">
          {!isWeb && (
            <div>
              <Label htmlFor="url">Alamat server</Label>
              <Input id="url" placeholder="https://leads.example.com" value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} />
            </div>
          )}
          <div>
            <Label htmlFor="user">Username</Label>
            <Input id="user" autoComplete="username" value={username} onChange={(e) => setUsername(e.target.value)} />
          </div>
          <div>
            <Label htmlFor="pw">Password</Label>
            <Input
              id="pw"
              type="password"
              autoComplete="current-password"
              autoFocus
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </div>
        </div>
        {error && <p className="mt-3 text-danger">{error}</p>}
        <Button className="mt-5 w-full" variant="primary" type="submit" disabled={loading || !baseUrl || !username || !password}>
          {loading ? "Masuk…" : "Masuk"}
        </Button>
        {isMock && <p className="mt-4 text-center text-sm text-ink-3">Mode contoh: data fiktif, password apa saja.</p>}
      </form>
    </div>
  );
}

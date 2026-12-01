"use client";
import { useState } from 'react';
import { Streamdown } from 'streamdown';
import { code } from '@streamdown/code';
import { Button } from '@/components/ui/button';
export default function BacktestScript({ script }: { script?: string | null }) {
  const [notice, setNotice] = useState('');
  const fence = '`'.repeat(Math.max(3, ...(script?.match(/`+/g) ?? []).map((s) => s.length + 1)));
  return <div><div className="mb-4 flex items-center justify-between gap-4"><p className="text-sm text-muted-foreground">Read-only script saved with this historical backtest.</p><Button variant="outline" size="sm" disabled={!script} onClick={async () => { try { await navigator.clipboard.writeText(script!); setNotice('Copied'); } catch { setNotice('Unable to copy; select manually.'); } }}>Copy Script</Button></div><p role="status" className="text-xs text-muted-foreground">{notice}</p>{script ? <div className="max-h-[70vh] overflow-auto rounded-xl border p-4 text-xs"><Streamdown plugins={{ code }}>{`${fence}python\n${script}\n${fence}`}</Streamdown></div> : <p>No saved script is available.</p>}</div>;
}

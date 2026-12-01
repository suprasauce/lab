import type { Metadata } from 'next';
import { AppShell } from '@/components/chat/app-shell';
import { TooltipProvider } from '@/components/ui/tooltip';
import './globals.css';
export const metadata: Metadata = { title: 'Lab', description: 'Build and backtest trading strategies.' };
export default function RootLayout({ children }: { children: React.ReactNode }) {
  return <html lang="en" className="dark"><body><TooltipProvider><AppShell>{children}</AppShell></TooltipProvider></body></html>;
}

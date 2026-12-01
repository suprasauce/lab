import { SidebarTrigger } from '@/components/ui/sidebar';
export default function Layout({ children }: { children: React.ReactNode }) {
 return <div className="h-dvh overflow-auto"><header className="flex h-14 items-center border-b px-4"><SidebarTrigger /><span className="ml-3 text-sm">My Backtests</span></header><main className="backtest-page mx-auto max-w-7xl p-4 md:p-8">{children}</main></div>;
}

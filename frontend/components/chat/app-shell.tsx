"use client";
import { usePathname } from 'next/navigation';
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar';
import { AppSidebar } from './app-sidebar';
import { ChatShell } from './shell';
export function AppShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  return <SidebarProvider><AppSidebar /><SidebarInset>
    {pathname.startsWith('/backtests') ? children : <ChatShell />}
  </SidebarInset></SidebarProvider>;
}

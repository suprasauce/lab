"use client";
// Adapted from vercel/chatbot components/chat/app-sidebar.tsx (Apache-2.0).
import { BarChart3, MessageSquare, PenSquare } from 'lucide-react';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import useSWR from 'swr';
import { fetcher } from '@/lib/api';
import type { Chat } from '@/lib/types';
import { Sidebar, SidebarContent, SidebarFooter, SidebarGroup, SidebarGroupContent, SidebarHeader, SidebarMenu, SidebarMenuButton, SidebarMenuItem, SidebarTrigger, useSidebar } from '@/components/ui/sidebar';
export function AppSidebar() {
  const pathname = usePathname();
  const { setOpenMobile } = useSidebar();
  const { data, error, mutate } = useSWR<{ chats: Chat[]; hasMore: boolean }>('/api/history?limit=100', fetcher);
  return <Sidebar collapsible="icon">
    <SidebarHeader className="pt-3"><SidebarMenu><SidebarMenuItem className="flex items-center justify-between">
      <SidebarMenuButton asChild><Link href="/" onClick={() => setOpenMobile(false)}><MessageSquare className="size-4" /><span className="font-semibold">Lab</span></Link></SidebarMenuButton><SidebarTrigger />
    </SidebarMenuItem></SidebarMenu></SidebarHeader>
    <SidebarContent><SidebarGroup><SidebarGroupContent><SidebarMenu>
      <SidebarMenuItem><SidebarMenuButton asChild tooltip="New chat"><Link href="/" onClick={() => { setOpenMobile(false); if (pathname === '/') window.dispatchEvent(new Event('lab-new-chat')); }}><PenSquare /><span>New chat</span></Link></SidebarMenuButton></SidebarMenuItem>
      <SidebarMenuItem><SidebarMenuButton asChild tooltip="My Backtests" isActive={pathname.startsWith('/backtests')}><Link href="/backtests" onClick={() => setOpenMobile(false)}><BarChart3 /><span>My Backtests</span></Link></SidebarMenuButton></SidebarMenuItem>
    </SidebarMenu></SidebarGroupContent></SidebarGroup>
    <SidebarGroup className="group-data-[collapsible=icon]:hidden"><p className="px-2 pb-3 text-xs text-muted-foreground">Conversations</p>
      {error && <button className="px-2 text-left text-xs text-destructive" onClick={() => void mutate()}>Unable to load chats. Retry</button>}
      {data?.chats.length === 0 && <p className="px-2 text-xs text-muted-foreground">Your chats will appear here.</p>}
      <SidebarMenu>{data?.chats.map((chat) => <SidebarMenuItem key={chat.id}><SidebarMenuButton asChild isActive={pathname === `/chat/${chat.id}`}><Link href={`/chat/${chat.id}`} onClick={() => setOpenMobile(false)}><span className="truncate">{chat.title}</span></Link></SidebarMenuButton></SidebarMenuItem>)}</SidebarMenu>
      {data?.hasMore && <p className="mt-3 px-2 text-xs text-muted-foreground">Showing the latest 100 chats.</p>}
    </SidebarGroup></SidebarContent>
    <SidebarFooter className="border-t border-sidebar-border px-4 py-4 text-xs text-muted-foreground"><span className="group-data-[collapsible=icon]:hidden">Lab workspace</span></SidebarFooter>
  </Sidebar>;
}

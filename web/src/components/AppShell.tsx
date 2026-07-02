import type { ReactNode } from "react";
import { NavLink } from "react-router-dom";
import { motion } from "motion/react";
import { cn } from "../lib/cn";
import { PowerButton } from "./PowerButton";
import { Wordmark } from "./ui/Logo";
import {
  IconBroadcast,
  IconHome,
  IconSettings,
  IconShield,
  IconSync,
  IconWifi,
} from "./ui/icons";

interface NavItem {
  to: string;
  label: string;
  icon: (p: { className?: string }) => ReactNode;
}

const NAV: NavItem[] = [
  { to: "/", label: "Overview", icon: IconHome },
  { to: "/wifi", label: "Internet", icon: IconWifi },
  { to: "/hotspot", label: "Hotspot", icon: IconBroadcast },
  { to: "/tailscale", label: "Tailscale", icon: IconShield },
  { to: "/sync", label: "Sync", icon: IconSync },
  { to: "/settings", label: "Settings", icon: IconSettings },
];

// The app chrome: a fixed sidebar on desktop, a floating bottom bar on mobile.
// Content scrolls between them. `end` on the overview link keeps it from
// matching every route.
export function AppShell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-dvh w-full">
      <Sidebar />
      <main className="scroll-slim flex-1 px-5 pb-28 pt-6 sm:px-8 sm:pt-10 md:pb-12">
        {children}
      </main>
      <MobileBar />
      <PowerButton />
    </div>
  );
}

function Sidebar() {
  return (
    <aside className="sticky top-0 hidden h-dvh w-60 shrink-0 flex-col border-r border-hairline px-4 py-6 md:flex">
      <div className="px-2">
        <Wordmark />
      </div>
      <nav className="mt-8 flex flex-col gap-1">
        {NAV.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.to === "/"}
            className={({ isActive }) =>
              cn(
                "no-tap-highlight group relative flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm transition-colors",
                isActive ? "text-fg" : "text-muted hover:text-fg",
              )
            }
          >
            {({ isActive }) => (
              <>
                {isActive && (
                  <motion.span
                    layoutId="nav-active"
                    className="absolute inset-0 rounded-xl bg-white/[0.06]"
                    transition={{ type: "spring", stiffness: 400, damping: 34 }}
                  />
                )}
                <span className="relative z-10 flex items-center gap-3">
                  <item.icon className={cn("size-5", isActive && "text-accent")} />
                  {item.label}
                </span>
              </>
            )}
          </NavLink>
        ))}
      </nav>
      <div className="mt-auto px-3 text-xs text-faint">v0.1 · on the move</div>
    </aside>
  );
}

function MobileBar() {
  return (
    <nav className="glass fixed inset-x-0 bottom-0 z-40 flex items-stretch justify-around border-t border-hairline px-2 pb-[env(safe-area-inset-bottom)] md:hidden">
      {NAV.map((item) => (
        <NavLink
          key={item.to}
          to={item.to}
          end={item.to === "/"}
          className={({ isActive }) =>
            cn(
              "no-tap-highlight relative flex flex-1 flex-col items-center gap-1 py-2.5 text-[10px] font-medium transition-colors",
              isActive ? "text-accent" : "text-faint",
            )
          }
        >
          {({ isActive }) => (
            <>
              <item.icon className="size-5" />
              <span>{item.label}</span>
              {isActive && (
                <motion.span
                  layoutId="mobile-active"
                  className="absolute -top-px h-0.5 w-8 rounded-full bg-accent"
                  transition={{ type: "spring", stiffness: 400, damping: 32 }}
                />
              )}
            </>
          )}
        </NavLink>
      ))}
    </nav>
  );
}

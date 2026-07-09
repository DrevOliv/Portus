import type { ReactNode } from "react";
import { NavLink } from "react-router-dom";
import { motion } from "motion/react";
import { cn } from "../lib/cn";
import { PowerButton } from "./PowerButton";
import { useUpdates } from "./UpdatesProvider";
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

interface NavGroup {
  label?: string; // a gray section heading in the sidebar; groups without one run flush
  items: NavItem[];
}

// The sidebar groups the tabs: the day-to-day pages up top, then a "Settings"
// section holding each feature's own configuration page. Every feature keeps its
// own icon + page (the layout the app was designed around).
const NAV: NavGroup[] = [
  {
    items: [
      { to: "/", label: "Overview", icon: IconHome },
      { to: "/backup", label: "Backup", icon: IconSync },
    ],
  },
  {
    label: "Settings",
    items: [
      { to: "/wifi", label: "Internet", icon: IconWifi },
      { to: "/hotspot", label: "Hotspot", icon: IconBroadcast },
      { to: "/tailscale", label: "Tailscale", icon: IconShield },
      { to: "/settings", label: "General", icon: IconSettings },
    ],
  },
];

// Flat list for the mobile bar, which has no room for section headings.
const NAV_FLAT: NavItem[] = NAV.flatMap((g) => g.items);

// The app chrome: a fixed sidebar on desktop, a floating bottom bar on mobile.
// Content scrolls between them. `end` on the overview link keeps it from
// matching every route.
export function AppShell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-dvh w-full">
      <Sidebar />
      {/* min-w-0: without it this flex item defaults to min-width:auto and grows
          to fit its widest content (e.g. the long SSH-key <pre>), pushing every
          card off-screen on mobile instead of letting the <pre> scroll. */}
      <main className="scroll-slim min-w-0 flex-1 px-5 pb-28 pt-6 sm:px-8 sm:pt-10 md:pb-12">
        {children}
      </main>
      <MobileBar />
      <PowerButton />
    </div>
  );
}

function Sidebar() {
  const { hasUpdate, availability } = useUpdates();
  return (
    <aside className="sticky top-0 hidden h-dvh w-60 shrink-0 flex-col border-r border-hairline px-4 py-6 md:flex">
      <div className="px-2">
        <Wordmark />
      </div>
      <nav className="mt-8 flex flex-col gap-1">
        {NAV.map((group, gi) => (
          <div key={group.label ?? gi} className={cn("flex flex-col gap-1", gi > 0 && "mt-6")}>
            {group.label && (
              <p className="px-3 pb-1 text-[11px] font-medium uppercase tracking-wider text-faint">{group.label}</p>
            )}
            {group.items.map((item) => (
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
                      <NavIcon Icon={item.icon} className={cn("size-5", isActive && "text-accent")} dot={item.to === "/settings" && hasUpdate} />
                      {item.label}
                    </span>
                  </>
                )}
              </NavLink>
            ))}
          </div>
        ))}
      </nav>
      <div className="mt-auto px-3 text-xs text-faint">
        {availability?.app.current ? `v${availability.app.current} · ` : ""}on the move
      </div>
    </aside>
  );
}

// NavIcon renders a nav icon with an optional red notification dot (e.g. "an
// update is available" on the Settings item).
function NavIcon({ Icon, className, dot }: { Icon: NavItem["icon"]; className?: string; dot?: boolean }) {
  return (
    <span className="relative">
      <Icon className={className} />
      {dot && <span className="absolute -right-1 -top-1 size-2 rounded-full bg-bad ring-2 ring-ink" />}
    </span>
  );
}

function MobileBar() {
  const { hasUpdate } = useUpdates();
  return (
    <nav className="glass fixed inset-x-0 bottom-0 z-40 flex items-stretch justify-around border-t border-hairline px-2 pb-[env(safe-area-inset-bottom)] md:hidden">
      {NAV_FLAT.map((item) => (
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
              <NavIcon Icon={item.icon} className="size-5" dot={item.to === "/settings" && hasUpdate} />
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

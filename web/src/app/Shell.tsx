import { type ReactNode, useEffect, useState } from "react";
import { NavLink, useLocation, useNavigate } from "react-router-dom";
import { cx } from "../components/ui";
import { signOut } from "../lib/signout";
import { type Theme, applyTheme, currentTheme } from "./theme";
import { useApp } from "./context";

const icons: Record<string, string> = {
  Overview: "M3 11.500 12 4l9 7.500V20h-6v-6H9v6H3z",
  Map: "M3 6l6-2 6 2 6-2v14l-6 2-6-2-6 2zM9 4v14M15 6v14",
  Driving: "M12 21a9 9 0 1 1 9-9M12 12l4-4M12 12a1 1 0 1 0 .01 0M21 17l-3 4-2-2",
  Fleet: "M2 7h12v9H2zM14 10h4l4 3v3h-8zM6 19a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM18 19a2 2 0 1 0 0-4 2 2 0 0 0 0 4z",
  Routes: "M6 20a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM18 8a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM8 18h7a3 3 0 0 0 0-6H9a3 3 0 0 1 0-6h7",
  Production: "M3 20V9l5 3V9l5 3V9l5 3v8zM3 20h18M18 12V4h3v16M7 16h2M12 16h2",
  Jobs: "M4 7h16v13H4zM9 7V4h6v3M8 13l3 3 5-6",
  Ranking: "M4 20v-7h5v7M9.500 20V8h5v12M15 20v-5h5v5M3 20h18",
  Challenges: "M12 21a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM12 13V9M9 2h6M12 2v3M18 6l1.500-1.500",
  Races: "M5 21V4M5 4h15v10H5M10 4v10M15 4v10M5 9h15",
  Goals: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 16.500a4.500 4.500 0 1 0 0-9 4.500 4.500 0 0 0 0 9zM12 12h.01",
  Condition: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM12 3v6M12 15v6M3 12h6M15 12h6",
  Trips: "M4 4v16h16M7 15l4-5 3 3 5-7",
  Analytics: "M5 20V11M12 20V4M19 20v-6",
  App: "M4 5h16v11H4zM9 20h6M12 16v4",
  Organization: "M9 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM3 20c0-4 3-6 6-6s6 2 6 6M16 11a2.500 2.500 0 1 0 0-5M17 14c2.500.500 4 2.500 4 6",
};
const nav: [string, string][] = [
  ["/", "Overview"], ["/map", "Map"], ["/driving", "Driving"], ["/fleet", "Fleet"], ["/routes", "Routes"], ["/production", "Production"], ["/jobs", "Jobs"],
  ["/trips", "Trips"], ["/condition", "Condition"], ["/ranking", "Ranking"], ["/goals", "Goals"], ["/challenges", "Challenges"], ["/races", "Races"], ["/analytics", "Analytics"], ["/agents", "App"], ["/organization", "Organization"],
];
const mobile = new Set(["Overview", "Map", "Driving", "Fleet"]);

function Icon({ name }: { name: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden className="size-5 shrink-0" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
      <path d={icons[name]} />
    </svg>
  );
}

export function Shell({ children }: { children: ReactNode }) {
  const { company, companies, selectCompany, user } = useApp();
  const [open, setOpen] = useState(false);
  const [theme, setTheme] = useState<Theme>(currentTheme);
  const location = useLocation();
  const navigate = useNavigate();
  useEffect(() => setOpen(false), [location.pathname]);

  const links = (
    <nav aria-label="Main" className="grid gap-0.5">
      {nav.map(([to, label]) => (
        <NavLink key={to} to={to} end={to === "/"} className={({ isActive }) => cx("flex min-h-9 items-center gap-3 rounded-md px-3 pt-0.5 font-semibold", isActive ? "bg-white text-[#0b5cad]" : "text-white/90 hover:bg-white/12")}>
          <Icon name={label} />
          {label}
        </NavLink>
      ))}
    </nav>
  );
  const account = (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-3 text-white">
      <label className="grid grid-cols-[minmax(0,1fr)] gap-1 text-sm">
        Organization
        <select
          value={company.id}
          onChange={(e) => (e.target.value === "+" ? navigate("/welcome") : selectCompany(e.target.value))}
          className="min-h-10 w-full rounded-md border border-white/40 bg-[#094b8d] px-2 pt-0.5 text-base font-semibold text-white"
        >
          {companies.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
              {c.isDemo ? " (demo)" : ""}
            </option>
          ))}
          <option value="+">Create another…</option>
        </select>
      </label>
      <div className="flex items-center justify-between gap-2 text-sm">
        <NavLink to="/profile" title="My profile" className="min-w-0 truncate font-semibold underline-offset-4 hover:underline">
          {user.name}
        </NavLink>
        <button type="button" onClick={() => void signOut()} className="shrink-0 rounded px-1.5 py-1 font-semibold underline-offset-4 hover:underline">
          Sign out
        </button>
      </div>
      <label className="flex items-center justify-between gap-2 text-sm">
        Appearance
        <select
          value={theme}
          onChange={(e) => {
            const t = e.target.value as Theme;
            setTheme(t);
            applyTheme(t);
          }}
          className="rounded border border-white/40 bg-[#094b8d] px-1.5 py-1 text-white"
        >
          <option value="system">Automatic</option>
          <option value="light">Day</option>
          <option value="dark">Night</option>
        </select>
      </label>
    </div>
  );
  return (
    <div className="flex h-dvh flex-col lg:flex-row">
      <a href="#main" className="sr-only z-[3000] rounded bg-surface p-3 focus:not-sr-only focus:absolute">
        Skip to content
      </a>
      {/* The sidebar is a motorway sign: blue, with a white inner border. */}
      <aside className="hidden w-60 shrink-0 bg-[#0b5cad] p-2 lg:block">
        <div className="flex h-full min-w-0 flex-col justify-between gap-6 overflow-x-hidden overflow-y-auto rounded-lg border-2 border-white p-3">
          <div>
            <p className="mb-4 px-3 pt-2 text-xl leading-tight font-extrabold text-white">Motor Town Fleet</p>
            {links}
          </div>
          {account}
        </div>
      </aside>
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        {company.isDemo && (
          <p className="bg-marker px-4 pt-1.5 pb-1 text-center font-semibold text-[#17232d]">Demo organization: all vehicles and positions are simulated.</p>
        )}
        <main id="main" tabIndex={-1} className="min-h-0 flex-1 overflow-y-auto outline-none">
          {children}
        </main>
      </div>
      <nav aria-label="Main" className="fixed inset-x-0 bottom-0 z-[1100] flex bg-[#0b5cad] pb-[env(safe-area-inset-bottom)] text-white lg:hidden">
        {nav.filter(([, l]) => mobile.has(l)).map(([to, label]) => (
          <NavLink key={to} to={to} end={to === "/"} className={({ isActive }) => cx("grid flex-1 justify-items-center gap-0.5 border-t-4 pt-1.5 pb-1 text-xs font-semibold", isActive ? "border-white" : "border-transparent")}>
            <Icon name={label} />
            {label}
          </NavLink>
        ))}
        <button type="button" onClick={() => setOpen(!open)} aria-expanded={open} aria-controls="more" className="grid flex-1 justify-items-center gap-0.5 border-t-4 border-transparent pt-1.5 pb-1 text-xs font-semibold">
          <svg viewBox="0 0 24 24" aria-hidden className="size-5" stroke="currentColor" strokeWidth="2.200" strokeLinecap="round">
            <path d="M4 7h16M4 12h16M4 17h16" />
          </svg>
          More
        </button>
      </nav>
      {open && (
        <div id="more" className="fixed inset-x-0 bottom-0 z-[1050] grid max-h-[85dvh] gap-5 overflow-y-auto rounded-t-2xl bg-[#0b5cad] p-5 pb-24 shadow-2xl lg:hidden">
          {links}
          {account}
        </div>
      )}
    </div>
  );
}

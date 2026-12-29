import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Navigate, Route, Routes, useLocation } from "react-router-dom";
import { Loaded } from "../components/ui";
import { ConnectAppPage } from "../features/auth/ConnectAppPage";
import { InvitePage } from "../features/auth/InvitePage";
import { LoginPage } from "../features/auth/LoginPage";
import { SetupPage } from "../features/auth/SetupPage";
import { WelcomePage } from "../features/auth/WelcomePage";
import { keepSignedIn, pb } from "../lib/api";
import { useCollection, useThresholds, useUser } from "../lib/data";
import type { Company, Membership } from "../types";
import { AppContext, type AppState } from "./context";
import { Shell } from "./Shell";

const OverviewPage = lazy(() => import("../features/dashboard/OverviewPage"));
const MapPage = lazy(() => import("../features/map/MapPage"));
const DrivingPage = lazy(() => import("../features/driving/DrivingPage"));
const FleetPage = lazy(() => import("../features/fleet/FleetPage"));
const RoutesPage = lazy(() => import("../features/routes/RoutesPage"));
const RouteEditorPage = lazy(() => import("../features/routes/RouteEditorPage"));
const TripsPage = lazy(() => import("../features/trips/TripsPage"));
const TripPage = lazy(() => import("../features/trips/TripPage"));
const ConditionPage = lazy(() => import("../features/condition/ConditionPage"));
const ProductionPage = lazy(() => import("../features/production/ProductionPage"));
const JobsPage = lazy(() => import("../features/jobs/JobsPage"));
const RankingPage = lazy(() => import("../features/ranking/RankingPage"));
const ChallengesPage = lazy(() => import("../features/challenges/ChallengesPage"));
const CockpitPage = lazy(() => import("../features/cockpit/CockpitPage"));
const RacesPage = lazy(() => import("../features/races/RacesPage"));
const GoalsPage = lazy(() => import("../features/goals/GoalsPage"));
const AnalyticsPage = lazy(() => import("../features/analytics/AnalyticsPage"));
const SettingsPage = lazy(() => import("../features/settings/SettingsPage"));
const ProfilePage = lazy(() => import("../features/settings/ProfilePage"));
const CompanyPage = lazy(() => import("../features/company/CompanyPage"));

const selectedKey = "fleet.company";

export function App() {
  const user = useUser();
  const client = useQueryClient();
  const location = useLocation();
  const userId = user?.id;
  const previous = useRef(userId);
  useEffect(() => {
    // Never show one account's data to the next one. Only a change counts: on the first
    // render, pages such as the invitation have already started their requests.
    if (previous.current && previous.current !== userId) client.clear();
    previous.current = userId;
  }, [userId, client]);
  if (location.pathname === "/invite") return <InvitePage />;
  if (location.pathname === "/setup") return <SetupPage />;
  if (!user) return <LoginPage />;
  return <SignedIn key={user.id} user={user} />;
}

function SignedIn({ user }: { user: AppState["user"] }) {
  const companies = useQuery({ queryKey: ["companies", user.id], queryFn: () => pb.collection("companies").getFullList<Company>({ sort: "created" }) });
  const [selected, setSelected] = useState(() => localStorage.getItem(selectedKey) ?? "");
  useEffect(() => void keepSignedIn(), []);
  const select = useCallback((id: string) => {
    localStorage.setItem(selectedKey, id);
    setSelected(id);
  }, []);
  const location = useLocation();
  return (
    <Loaded query={companies}>
      {(list) => {
        const company = list.find((c) => c.id === selected) ?? list[0];
        if (location.pathname === "/connect-app") return <ConnectAppPage user={user} companies={list} />;
        if (!company || location.pathname === "/welcome") return <WelcomePage user={user} hasCompany={!!company} onCreated={select} />;
        return <InCompany key={company.id} user={user} company={company} companies={list} select={select} />;
      }}
    </Loaded>
  );
}

function InCompany({ user, company, companies, select }: { user: AppState["user"]; company: Company; companies: Company[]; select: (id: string) => void }) {
  const location = useLocation();
  const members = useCollection<Membership>("memberships", company.id, { expand: "user" });
  const thresholds = useThresholds(company.id);
  const client = useQueryClient();
  const state = useMemo<AppState | null>(() => {
    const membership = members.data?.find((m) => m.user === user.id);
    if (!members.data || !membership) return null;
    const role = membership.role;
    return {
      user, company, companies, membership, members: members.data, thresholds, selectCompany: select,
      can: { own: role === "owner", manage: role === "owner" || role === "admin", plan: role !== "viewer" },
      memberName: (id) => members.data.find((m) => m.user === id)?.expand?.user?.name ?? "Former member",
    };
  }, [user, company, companies, members.data, thresholds, select]);
  const removed = !!members.data && !state;
  useEffect(() => {
    if (removed) void client.invalidateQueries({ queryKey: ["companies"] });
  }, [removed, client]);
  return (
    <Loaded query={members}>
      {() =>
        state && (
          <AppContext value={state}>
            {location.pathname === "/cockpit" ? (
              <Suspense fallback={null}><CockpitPage /></Suspense>
            ) : (
            <Shell>
              <Suspense fallback={<p role="status" className="p-6 text-soft">Loading…</p>}>
                <Routes>
                  <Route path="/" element={<OverviewPage />} />
                  <Route path="/map" element={<MapPage />} />
                  <Route path="/driving" element={<DrivingPage />} />
                  <Route path="/fleet" element={<FleetPage />} />
                  <Route path="/routes" element={<RoutesPage />} />
                  <Route path="/routes/:id" element={<RouteEditorPage />} />
                  <Route path="/trips" element={<TripsPage />} />
                  <Route path="/trips/:id" element={<TripPage />} />
                  <Route path="/jobs" element={<JobsPage />} />
                  <Route path="/challenges" element={<ChallengesPage />} />
                  <Route path="/races" element={<RacesPage />} />
                  <Route path="/goals" element={<GoalsPage />} />
                  <Route path="/ranking" element={<RankingPage />} />
                  <Route path="/condition" element={<ConditionPage />} />
                  <Route path="/production" element={<ProductionPage />} />
                  <Route path="/analytics" element={<AnalyticsPage />} />
                  <Route path="/agents" element={<SettingsPage />} />
                  <Route path="/organization" element={<CompanyPage />} />
                  <Route path="/profile" element={<ProfilePage />} />
                  <Route path="*" element={<Navigate to="/" replace />} />
                </Routes>
              </Suspense>
            </Shell>
            )}
          </AppContext>
        )
      }
    </Loaded>
  );
}

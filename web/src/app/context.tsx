import { createContext, useContext } from "react";
import type { Thresholds } from "../lib/freshness";
import type { Company, Membership } from "../types";

export interface AppState {
  user: { id: string; name: string; email: string };
  company: Company;
  companies: Company[];
  membership: Membership;
  members: Membership[];
  thresholds: Thresholds;
  selectCompany: (id: string) => void;
  /** Hides actions the role cannot use. The server enforces the same rules. */
  can: { manage: boolean; plan: boolean; own: boolean };
  memberName: (userId: string) => string;
}
export const AppContext = createContext<AppState | null>(null);

export function useApp(): AppState {
  const s = useContext(AppContext);
  if (!s) throw new Error("no organization selected");
  return s;
}

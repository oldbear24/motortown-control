import type { Role } from "../../types";

export const roleNames: Record<Role, string> = { owner: "Owner", admin: "Administrator", dispatcher: "Dispatcher", viewer: "Driver" };
export const roleHelp: Record<Role, string> = {
  owner: "Everything, including deleting the organization",
  admin: "Members, agents, maps, fleet and routes",
  dispatcher: "Fleet and routes",
  viewer: "Sees everything, connects their own PC",
};

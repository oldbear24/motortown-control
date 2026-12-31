import { useEffect, useMemo, useState } from "react";
import { Check } from "../../components/ui";
import type { MapPlace } from "../../types";
import type { WorldMap } from "./worldMap";

interface Kind {
  label: string;
  /** Path in a 24 × 24 box. Names are shown as text instead. */
  icon?: string;
  color?: string;
  on: boolean;
}
const pin = "M12 21c-4-5-6-8-6-11a6 6 0 0 1 12 0c0 3-2 6-6 11z";
export const placeKinds: Record<string, Kind> = {
  town: { label: "Towns", on: true },
  landmark: { label: "Smaller places", on: false },
  fuel: { label: "Fuel", color: "#b3261e", icon: "M5 21V4h9v17M4 21h11M7 7h5v4H7zM14 11h2v6a2 2 0 0 0 4 0V9l-3-3", on: true },
  charger: { label: "Chargers", color: "#1d7a43", icon: "M13 2 5 14h6l-1 8 9-13h-6z", on: false },
  car_wash: { label: "Car washes", color: "#0b7a99", icon: "M4 17h16v-4l-2-5H6l-2 5zM7 17v2M17 17v2M7 3v1M12 2v2M17 3v1", on: true },
  weigh_station: { label: "Weigh stations", color: "#6a4ce2", icon: "M4 20h16L17 9H7zM12 9V5M9 5h6M12 13v3", on: true },
  dealer: { label: "Dealers", color: "#b0277f", icon: "M4 16h16v-3l-2-5H6l-2 5zM7 16v2M17 16v2M7 13h2M15 13h2", on: true },
  parking_large: { label: "Truck parking", color: "#0b5cad", icon: "M8 20V4h5a4 4 0 0 1 0 9H8", on: false },
  parking: { label: "Parking", color: "#51606b", icon: "M8 20V4h5a4 4 0 0 1 0 9H8", on: false },
  house: { label: "Houses", color: "#8a5a00", icon: "M4 12l8-7 8 7M6 11v9h12v-9M10 20v-5h4v5", on: false },
  race_track: { label: "Race tracks", color: "#17232d", icon: "M5 21V4h14l-3 4 3 4H5", on: false },
  site: { label: "Production sites", color: "#0b5cad", icon: "M4 20V10l5 3v-3l5 3V5h5v15z", on: false },
  // Places that the organization has entered itself.
  depot: { label: "Depots", color: "#17232d", icon: pin, on: true },
  garage: { label: "Garages", color: "#17232d", icon: pin, on: true },
  delivery: { label: "Delivery points", color: "#17232d", icon: pin, on: true },
  bus_stop: { label: "Bus stops", color: "#17232d", icon: pin, on: true },
  taxi: { label: "Taxi stands", color: "#17232d", icon: pin, on: true },
  other: { label: "Other places", color: "#17232d", icon: pin, on: true },
};
export const kindOf = (kind: string): Kind => placeKinds[kind] ?? { label: kind.charAt(0).toUpperCase() + kind.slice(1).replaceAll("_", " "), color: "#51606b", icon: pin, on: false };

const storeKey = "fleet.places";
function stored(): Record<string, boolean> {
  try {
    return JSON.parse(localStorage.getItem(storeKey) ?? "{}") as Record<string, boolean>;
  } catch {
    return {};
  }
}

/** Points of interest of the imported world. The choice of kinds is remembered on this device. */
export function usePlaces(map: WorldMap | null, places: MapPlace[] | null | undefined) {
  const [chosen, setChosen] = useState(stored);
  const kinds = useMemo(() => {
    const count = new Map<string, number>();
    for (const p of places ?? []) count.set(p.kind, (count.get(p.kind) ?? 0) + 1);
    const order = Object.keys(placeKinds);
    return [...count].map(([kind, n]) => ({ kind, n, label: kindOf(kind).label })).sort((a, b) => (order.indexOf(a.kind) + 100) % 100 - ((order.indexOf(b.kind) + 100) % 100));
  }, [places]);
  const isOn = (kind: string) => chosen[kind] ?? kindOf(kind).on;
  useEffect(() => {
    const on = (kind: string) => chosen[kind] ?? kindOf(kind).on;
    map?.setPlaces((places ?? []).filter((p) => on(p.kind)).map((p) => ({ ...p, label: kindOf(p.kind).label, icon: kindOf(p.kind).icon, color: kindOf(p.kind).color })));
  }, [map, places, chosen]);
  const set = (kind: string, on: boolean) => {
    const next = { ...chosen, [kind]: on };
    setChosen(next);
    localStorage.setItem(storeKey, JSON.stringify(next));
  };
  return { kinds, isOn, set };
}

export function PlaceToggles({ places }: { places: ReturnType<typeof usePlaces> }) {
  if (!places.kinds.length) return null;
  return (
    <details open className="border-t border-line pt-3">
      <summary className="mb-2 font-bold">Points of interest</summary>
      <div className="grid gap-2">
        {places.kinds.map(({ kind, n, label }) => <Check key={kind} label={`${label} (${n})`} checked={places.isOn(kind)} onChange={(on) => places.set(kind, on)} />)}
      </div>
    </details>
  );
}

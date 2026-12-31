import { useEffect, useRef, useState } from "react";
import { WorldMap } from "./worldMap";

/** Creates the map once and hands it to the parent. */
export function WorldMapView({ onReady, label, className }: { onReady: (map: WorldMap | null) => void; label: string; className?: string }) {
  const element = useRef<HTMLDivElement>(null);
  const ready = useRef(onReady);
  useEffect(() => {
    ready.current = onReady;
  }, [onReady]);
  useEffect(() => {
    if (!element.current) return;
    const map = new WorldMap(element.current);
    ready.current(map);
    return () => {
      ready.current(null);
      map.destroy();
    };
  }, []);
  return <div ref={element} role="application" aria-label={label} className={className ?? "h-full w-full"} />;
}

export function useWorldMap(): [WorldMap | null, (map: WorldMap | null) => void] {
  return useState<WorldMap | null>(null);
}

/** Lets places and points of the map be chosen as a destination. */
export function useMapGo(map: WorldMap | null, onGo: WorldMap["onGo"] | undefined): void {
  useEffect(() => {
    if (map) map.onGo = onGo ?? null;
  }, [map, onGo]);
}

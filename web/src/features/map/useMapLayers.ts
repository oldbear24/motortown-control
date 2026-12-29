import { useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useRef } from "react";
import { useApp } from "../../app/context";
import { call, pb, query } from "../../lib/api";
import { applyAffine, corners, firstView } from "../../lib/coords";
import { useCollection } from "../../lib/data";
import type { LiveState, MapDataset, MapPoint, RouteGraph } from "../../types";
import type { MapImage, WorldMap } from "./worldMap";

interface Driven {
  cursor: number;
  lines: number[];
}

/** The roads that members have driven. Only new pieces are loaded after the first time. */
function useDrivenRoads(company: string) {
  const client = useQueryClient();
  const key = ["driven", company];
  return useQuery({
    queryKey: key,
    refetchInterval: 15_000,
    structuralSharing: false,
    queryFn: async () => {
      const old = client.getQueryData<Driven>(key) ?? { cursor: 0, lines: [] };
      let cursor = old.cursor;
      const added: number[][] = [];
      for (let more = true; more; ) {
        const page = await call<Driven & { more: boolean }>("GET", `/map/driven${query({ company, after: cursor })}`);
        cursor = page.cursor;
        more = page.more;
        if (page.lines.length) added.push(page.lines);
      }
      return added.length ? { cursor, lines: old.lines.concat(...added) } : old;
    },
  });
}

async function loadImage(d: MapDataset): Promise<MapImage | null> {
  if (!d.transform) return null;
  // Map files are protected: a short-lived file token gives access to members only.
  const res = await fetch(pb.files.getURL(d, d.image, { token: await pb.files.getToken() }));
  if (!res.ok) throw new Error("The map image could not be loaded.");
  return { url: URL.createObjectURL(await res.blob()), width: d.widthPx, height: d.heightPx, transform: d.transform, attribution: d.attribution || d.source };
}

function collectImages(results: { data: MapImage | null | undefined; isPending: boolean }[]) {
  return { images: results.flatMap((r) => (r.data ? [r.data] : [])), loading: results.some((r) => r.isPending) };
}

/** Loads the organization's map images, roads and places, draws them and chooses the first view. */
export function useMapLayers(map: WorldMap | null, show: { places: boolean; roads: boolean }, fitOnce = true) {
  const { company } = useApp();
  const datasets = useCollection<MapDataset>("map_datasets", company.id, { live: false });
  const graphs = useCollection<RouteGraph>("route_graphs", company.id, { live: false });
  const points = useCollection<MapPoint>("map_points", company.id);
  const live = useCollection<LiveState>("live_vehicle_states", company.id);
  const driven = useDrivenRoads(company.id);
  const graph = graphs.data?.at(-1);
  const roads = useQuery({
    queryKey: ["geometry", graph?.id],
    enabled: !!graph,
    staleTime: Number.POSITIVE_INFINITY,
    queryFn: () => call<{ lines: [number, number, number, number][] }>("GET", `/route-graphs/${graph?.id}/geometry`),
  });
  // All calibrated images are shown together, so a map can consist of several parts.
  const { images, loading } = useQueries({
    queries: (datasets.data ?? []).filter((d) => d.kind === "image" && d.transform).map((d) => ({
      queryKey: ["map-image", d.id, d.updated],
      staleTime: Number.POSITIVE_INFINITY,
      queryFn: () => loadImage(d),
    })),
    combine: collectImages,
  });
  useEffect(() => map?.setImages(images), [map, images]);
  useEffect(() => map?.setDriven(show.roads ? (driven.data?.lines ?? []) : []), [map, driven.data, show.roads]);
  useEffect(() => map?.setRoads(show.roads && !(graph?.world && images.length) ? (roads.data?.lines ?? []) : []), [map, roads.data, show.roads, graph?.world, images.length]); // the image of a world shows its roads already
  useEffect(() => map?.setPoints(show.places ? (points.data ?? []) : []), [map, points.data, show.places]);

  const known = useMemo(() => {
    const all: { x: number; y: number }[] = [...(points.data ?? [])];
    for (const [x, y] of roads.data?.lines ?? []) all.push({ x, y });
    const d = driven.data?.lines ?? [];
    for (let i = 0; i < d.length; i += 4) all.push({ x: d[i] as number, y: d[i + 1] as number });
    if (!all.length) for (const i of images) all.push(applyAffine(i.transform, 0, 0), applyAffine(i.transform, i.width, i.height));
    return corners(all);
  }, [points.data, roads.data, driven.data, images]);
  const vehicles = useMemo(() => (live.data ?? []).flatMap((s) => (s.position ? [s.position] : [])), [live.data]);
  // The first view needs everything. An image that fails to load does not block it.
  const ready = !!live.data && !!points.data && !!graphs.data && !!datasets.data && !loading && !!driven.data && (!graph || !!roads.data);
  const fitted = useRef<WorldMap | null>(null);
  useEffect(() => {
    // Once per map, as soon as there is something to look at. Later the user is in control.
    if (!map || !ready || !fitOnce || fitted.current === map) return;
    const view = firstView(vehicles, known);
    if (!view.length) return;
    map.fit(view);
    fitted.current = map;
  }, [map, ready, fitOnce, vehicles, known]);
  return { points: points.data ?? [], graphs: graphs.data ?? [], ready, known, vehicles, hasImages: images.length > 0, hasRoads: !!graph || !!driven.data?.lines.length };
}

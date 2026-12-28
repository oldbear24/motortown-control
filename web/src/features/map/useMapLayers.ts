import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { useApp } from "../../app/context";
import { call, pb } from "../../lib/api";
import { useCollection } from "../../lib/data";
import type { MapDataset, MapPoint, RouteGraph } from "../../types";
import type { WorldMap, XY } from "./worldMap";

/** Loads the organization's map image, roads and places and draws the enabled ones. */
export function useMapLayers(map: WorldMap | null, show: { places: boolean; roads: boolean }, fitOnce = true) {
  const { company } = useApp();
  const datasets = useCollection<MapDataset>("map_datasets", company.id, { live: false });
  const graphs = useCollection<RouteGraph>("route_graphs", company.id, { live: false });
  const points = useCollection<MapPoint>("map_points", company.id);
  const graph = graphs.data?.at(-1);
  const roads = useQuery({
    queryKey: ["geometry", graph?.id],
    enabled: !!graph,
    staleTime: Number.POSITIVE_INFINITY,
    queryFn: () => call<{ lines: [number, number, number, number][] }>("GET", `/route-graphs/${graph?.id}/geometry`),
  });
  const calibrated = datasets.data?.filter((d) => d.kind === "image" && d.transform);
  const dataset = calibrated?.find((d) => d.id === company.defaultMap) ?? calibrated?.at(-1);
  // Map files are protected: a short-lived file token gives access to members only.
  const image = useQuery({
    queryKey: ["map-image", dataset?.id, dataset?.updated],
    enabled: !!dataset,
    staleTime: Number.POSITIVE_INFINITY,
    queryFn: async () => {
      if (!dataset) return null;
      const res = await fetch(pb.files.getURL(dataset, dataset.image, { token: await pb.files.getToken() }));
      if (!res.ok) throw new Error("The map image could not be loaded.");
      return URL.createObjectURL(await res.blob());
    },
  });
  useEffect(() => {
    if (!map) return;
    map.setImage(dataset?.transform && image.data ? { url: image.data, width: dataset.widthPx, height: dataset.heightPx, transform: dataset.transform, attribution: dataset.attribution || dataset.source } : null);
  }, [map, dataset, image.data]);
  useEffect(() => map?.setRoads(show.roads ? (roads.data?.lines ?? []) : []), [map, roads.data, show.roads]);
  useEffect(() => map?.setPoints(show.places ? (points.data ?? []) : []), [map, points.data, show.places]);
  const extent: XY[] | undefined = roads.data?.lines.map(([x, y]) => ({ x, y })) ?? (points.data?.length ? points.data : undefined);
  const hasExtent = !!extent;
  useEffect(() => {
    if (map && extent && fitOnce) map.fit(extent);
    // Fitting again on every data update would fight the user's own panning.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [map, hasExtent, fitOnce]);
  return { dataset, points: points.data ?? [], graphs: graphs.data ?? [], hasBackground: !!dataset || !!graph };
}

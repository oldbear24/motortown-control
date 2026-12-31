import L from "leaflet";
import { applyAffine, fromLatLng, headingToCss, imageMatrix, toLatLng } from "../../lib/coords";
import type { Affine, MapPlace, MapPoint, Position } from "../../types";

export type XY = { x: number; y: number };

export interface VehicleMarker {
  id: string;
  name: string;
  detail: string;
  position: Position;
  headingDeg: number | null;
  current: boolean;
  own: boolean;
}

export interface MapImage {
  url: string;
  width: number;
  height: number;
  transform: Affine;
  attribution: string;
}

const css = (name: string) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

/** Background grid in game metres, so distances can be read without any map image. */
const Grid = L.GridLayer.extend({
  createTile(this: L.GridLayer, coords: L.Coords) {
    const tile = document.createElement("canvas");
    const size = this.getTileSize();
    tile.width = size.x;
    tile.height = size.y;
    const ctx = tile.getContext("2d");
    if (!ctx) return tile;
    const scale = 2 ** coords.z; // pixels per metre
    const step = gridStep(scale);
    ctx.strokeStyle = css("--line");
    ctx.lineWidth = 1;
    const left = (coords.x * size.x) / scale;
    const top = (coords.y * size.y) / scale;
    ctx.beginPath();
    for (let x = Math.ceil(left / step) * step; x < left + size.x / scale; x += step) {
      const px = Math.round((x - left) * scale) + 0.5;
      ctx.moveTo(px, 0);
      ctx.lineTo(px, size.y);
    }
    for (let y = Math.ceil(top / step) * step; y < top + size.y / scale; y += step) {
      const py = Math.round((y - top) * scale) + 0.5;
      ctx.moveTo(0, py);
      ctx.lineTo(size.x, py);
    }
    ctx.stroke();
    return tile;
  },
});

export function gridStep(pixelsPerMetre: number): number {
  const wanted = 90 / pixelsPerMetre;
  const power = 10 ** Math.floor(Math.log10(wanted));
  return [1, 2, 5, 10].map((f) => f * power).find((s) => s >= wanted) ?? 10 * power;
}

/** Roads that members have driven, drawn on canvas tiles because there can be many thousands. */
class DrivenRoads extends L.GridLayer {
  private static readonly size = 250; // metres per bucket
  private buckets = new Map<string, number[]>();
  private lines: readonly number[] = [];

  setLines(lines: readonly number[]): void {
    const { size } = DrivenRoads;
    this.buckets = new Map();
    this.lines = lines;
    for (let i = 0; i + 3 < lines.length; i += 4) {
      const key = `${Math.floor((lines[i] as number) / size)},${Math.floor((lines[i + 1] as number) / size)}`;
      const bucket = this.buckets.get(key);
      if (bucket) bucket.push(i);
      else this.buckets.set(key, [i]);
    }
    this.redraw();
  }
  override createTile(coords: L.Coords): HTMLElement {
    const tile = document.createElement("canvas");
    const px = this.getTileSize().x;
    tile.width = tile.height = px;
    const ctx = tile.getContext("2d");
    if (!ctx || !this.lines.length) return tile;
    const { size } = DrivenRoads;
    const scale = 2 ** coords.z;
    const left = (coords.x * px) / scale;
    const top = (coords.y * px) / scale;
    const span = px / scale;
    ctx.strokeStyle = css("--road");
    ctx.lineWidth = Math.max(2.5, 9 * scale);
    ctx.lineCap = "round";
    ctx.beginPath();
    // One extra bucket on each side, for pieces that cross the edge of the tile.
    for (let bx = Math.floor(left / size) - 1; bx <= Math.floor((left + span) / size) + 1; bx++)
      for (let by = Math.floor(top / size) - 1; by <= Math.floor((top + span) / size) + 1; by++)
        for (const i of this.buckets.get(`${bx},${by}`) ?? []) {
          ctx.moveTo(((this.lines[i] as number) - left) * scale, ((this.lines[i + 1] as number) - top) * scale);
          ctx.lineTo(((this.lines[i + 2] as number) - left) * scale, ((this.lines[i + 3] as number) - top) * scale);
        }
    ctx.stroke();
    return tile;
  }
}

/** An image placed with an arbitrary affine transform. Leaflet only supports aligned ones. */
class WorldImage extends L.Layer {
  private img: HTMLImageElement | null = null;
  private world: L.Map | null = null;

  constructor(
    private readonly url: string,
    private readonly w: number,
    private readonly h: number,
    private readonly transform: Affine,
    private readonly credit: string,
  ) {
    super();
  }
  override onAdd(map: L.Map): this {
    this.world = map;
    this.img = L.DomUtil.create("img", "world-image leaflet-zoom-hide", map.getPanes().tilePane);
    this.img.alt = "";
    this.img.src = this.url;
    map.on("zoomend viewreset", this.update, this);
    this.update();
    return this;
  }
  override onRemove(map: L.Map): this {
    this.img?.remove();
    map.off("zoomend viewreset", this.update, this);
    this.img = this.world = null;
    return this;
  }
  /** Leaflet inserts attributions as HTML, so user text is escaped here. */
  override getAttribution(): string {
    return escapeHtml(this.credit);
  }
  private update(): void {
    const map = this.world;
    if (!this.img || !map) return;
    const at = (px: number, py: number) => {
      const p = applyAffine(this.transform, px, py);
      return map.latLngToLayerPoint(toLatLng(p.x, p.y));
    };
    this.img.style.transform = imageMatrix(this.w, this.h, at(0, 0), at(this.w, 0), at(0, this.h));
  }
}

const pointGlyph: Record<MapPoint["type"], string> = { depot: "D", bus_stop: "B", delivery: "C", fuel: "F", garage: "G", taxi: "T", landmark: "L", other: "•" };

export interface SiteMarker {
  x: number;
  y: number;
  title: string;
  lines: string[];
  /** Large, with its name always visible. */
  strong?: boolean;
}

export interface PlaceMarker extends MapPlace {
  label: string;
  icon?: string | undefined;
  color?: string | undefined;
}

/** Descriptions keep away from the upper edge, where pages place their own buttons on the map. */
const popup: L.PopupOptions = { autoPanPaddingTopLeft: [8, 88], autoPanPaddingBottomRight: [8, 8] };

/** All drawing on the Leaflet map. React components only pass data in. */
export class WorldMap {
  readonly map: L.Map;
  private markers = new Map<string, L.Marker>();
  private groups = { image: L.layerGroup(), roads: L.layerGroup(), points: L.layerGroup(), trail: L.layerGroup(), course: L.layerGroup(), gains: L.layerGroup(), problems: L.layerGroup(), cursor: L.layerGroup(), sites: L.layerGroup(), names: L.layerGroup(), places: L.layerGroup(), route: L.layerGroup(), vehicles: L.layerGroup() };
  private grid = new (Grid as unknown as new (o: L.GridLayerOptions) => L.GridLayer)({ minZoom: -8, maxZoom: 3, noWrap: true });
  private readonly driven: DrivenRoads;
  private resize: ResizeObserver;
  private named: SiteMarker[] = [];
  private towns: PlaceMarker[] = [];
  onClick: ((p: XY) => void) | null = null;
  /** When set, clicking a place reports it instead of showing its name. */
  onPlace: ((p: MapPoint) => void) | null = null;
  /** When set, places and every point of the map offer to drive there. The name is null for a point without one. */
  onGo: ((p: XY, name: string | null) => void) | null = null;
  private closedAt = 0;
  private gone = false;
  /** The user moves the map by hand, or looks at a place. */
  onDrag: (() => void) | null = null;

  constructor(element: HTMLElement) {
    this.map = L.map(element, { crs: L.CRS.Simple, minZoom: -8, maxZoom: 3, zoomSnap: 0.25, fadeAnimation: false, zoomDelta: 0.75, attributionControl: false, zoomControl: false, center: [0, 0], zoom: -3 });
    L.control.zoom({ position: "bottomright" }).addTo(this.map);
    L.control.scale({ position: "bottomleft", imperial: false }).addTo(this.map);
    L.control.attribution({ position: "bottomleft", prefix: false }).addTo(this.map);
    // Fixed layers: a track must stay visible above the road it follows, no matter which
    // of them finishes loading first.
    ["driven", "roads", "trail", "route"].forEach((name, i) => {
      this.map.createPane(name).style.zIndex = String(410 + i * 10);
    });
    this.grid.addTo(this.map);
    this.driven = new DrivenRoads({ pane: "driven", minZoom: -8, maxZoom: 3, noWrap: true });
    this.driven.addTo(this.map);
    for (const g of Object.values(this.groups)) g.addTo(this.map);
    this.map.on("popupclose", () => (this.closedAt = performance.now()));
    this.map.on("click", (e) => {
      const p = fromLatLng(e.latlng);
      this.onClick?.(p);
      // The click that closes a description does nothing else.
      if (this.onGo && performance.now() - this.closedAt > 100) L.popup(popup).setLatLng(e.latlng).setContent(this.describe([], p, null)).openOn(this.map);
    });
    this.map.on("zoomend", this.nameSites);
    this.map.on("dragstart popupopen", () => this.onDrag?.());
    this.resize = new ResizeObserver(() => this.map.invalidateSize({ animate: false }));
    this.resize.observe(element);
    window.addEventListener("themechange", this.redraw);
  }

  private redraw = () => {
    this.grid.redraw();
    this.driven.redraw();
  };

  /** The text of a place, with a button to drive there where that is possible. */
  private describe(lines: (string | undefined)[], p: XY, name: string | null): HTMLElement {
    const box = document.createElement("div");
    for (const [i, line] of lines.entries()) {
      if (!line) continue;
      const row = document.createElement(i ? "div" : "strong");
      row.textContent = line;
      box.append(row);
    }
    if (this.onGo) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "go-button";
      button.textContent = "Drive here";
      button.addEventListener("click", () => {
        this.map.closePopup();
        this.onGo?.({ x: p.x, y: p.y }, name);
      });
      box.append(button);
    }
    return box;
  }

  destroy(): void {
    window.removeEventListener("themechange", this.redraw);
    this.resize.disconnect();
    this.gone = true;
    this.map.remove();
  }

  fit(points: XY[], maxZoom = -1): void {
    if (!points.length) return;
    // More room on the right, where the name plates are.
    this.map.fitBounds(L.latLngBounds(points.map((p) => toLatLng(p.x, p.y))), { maxZoom, animate: false, paddingTopLeft: [28, 40], paddingBottomRight: [84, 64] });
  }

  /** Distance between two places on the screen, in pixels. */
  pixels(a: XY, b: XY): number {
    return this.map.latLngToContainerPoint(toLatLng(a.x, a.y)).distanceTo(this.map.latLngToContainerPoint(toLatLng(b.x, b.y)));
  }

  setZoom(zoom: number): void {
    this.map.setZoom(zoom, { animate: false });
  }

  /** Moves the map only when the place is not visible any more. */
  reveal(p: XY): void {
    if (!this.map.getBounds().pad(-0.1).contains(toLatLng(p.x, p.y))) this.map.panTo(toLatLng(p.x, p.y), { animate: false });
  }

  /** Moves smoothly to a place that can be seen, and jumps to one far away: a flight there would only pass places by. */
  panTo(p: XY): void {
    const to = toLatLng(p.x, p.y);
    this.map.panTo(to, { animate: this.map.getBounds().contains(to) && !window.matchMedia("(prefers-reduced-motion: reduce)").matches });
  }

  setImages(images: MapImage[]): void {
    this.groups.image.clearLayers();
    // The grid helps on an empty map only.
    if (images.length) this.grid.remove();
    else this.grid.addTo(this.map);
    for (const i of images) this.groups.image.addLayer(new WorldImage(i.url, i.width, i.height, i.transform, i.attribution));
  }

  setDriven(lines: readonly number[]): void {
    this.driven.setLines(lines);
    this.map.getPane("driven")?.setAttribute("data-pieces", String(lines.length / 4));
  }

  setRoads(lines: [number, number, number, number][]): void {
    this.groups.roads.clearLayers();
    if (lines.length) L.polyline(lines.map(([a, b, c, d]) => [toLatLng(a, b), toLatLng(c, d)]), { pane: "roads", color: "var(--road)", weight: 5, interactive: false }).addTo(this.groups.roads);
  }

  setPoints(points: MapPoint[]): void {
    this.groups.points.clearLayers();
    for (const p of points) {
      const el = document.createElement("div");
      el.className = "stop-marker";
      el.style.cssText = "width:22px;height:22px;border-width:2px;border-radius:5px;border-color:#51606b";
      el.textContent = pointGlyph[p.type];
      L.marker(toLatLng(p.x, p.y), { icon: L.divIcon({ html: el, className: "", iconSize: [22, 22] }), title: p.label, alt: p.label, keyboard: false })
        .on("click", (e) => (this.onPlace ? this.onPlace(p) : L.popup(popup).setLatLng((e as L.LeafletMouseEvent).latlng).setContent(this.describe([p.label], p, p.label)).openOn(this.map)))
        .addTo(this.groups.points);
    }
  }

  /** Parts are separate lines: a hole in the data is never drawn as if it had been driven. */
  setTrail(parts: XY[][]): void {
    this.groups.trail.clearLayers();
    for (const part of parts) {
      const line = part.map((p) => toLatLng(p.x, p.y));
      L.polyline(line, { pane: "trail", color: "var(--surface)", weight: 8, opacity: 0.95, interactive: false }).addTo(this.groups.trail);
      L.polyline(line, { pane: "trail", color: "var(--series-1)", weight: 4, interactive: false }).addTo(this.groups.trail);
    }
  }

  /** Places of production as small dots with a short description. */
  setSites(sites: SiteMarker[], onClick?: (s: SiteMarker) => void): void {
    this.groups.sites.clearLayers();
    for (const s of sites) {
      const dot = L.circleMarker(toLatLng(s.x, s.y), { pane: "roads", radius: s.strong ? 7 : 5, color: "#fff", weight: 2, fillColor: "#0b5cad", fillOpacity: 1, bubblingMouseEvents: false });
      const box = () => this.describe([s.title, ...s.lines], s, s.title);
      if (onClick) dot.bindTooltip(box).on("click", () => onClick(s));
      else dot.bindPopup(box, popup);
      dot.addTo(this.groups.sites);
    }
    this.named = sites.filter((s) => s.strong);
    this.nameSites();
  }

  /** Points of interest: icons with a description, and towns as names. */
  setPlaces(places: PlaceMarker[]): void {
    this.groups.places.clearLayers();
    this.towns = places.filter((p) => !p.icon);
    for (const p of places) {
      if (!p.icon) continue;
      const el = document.createElement("div");
      el.className = "place-marker";
      el.style.background = p.color ?? "#51606b";
      const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
      svg.setAttribute("viewBox", "0 0 24 24");
      const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
      path.setAttribute("d", p.icon);
      svg.append(path);
      el.append(svg);
      L.marker(toLatLng(p.x, p.y), { icon: L.divIcon({ html: el, className: "", iconSize: [20, 20] }), title: `${p.label}: ${p.name}`, alt: `${p.label}: ${p.name}`, keyboard: false, zIndexOffset: -500 })
        .bindPopup(() => this.describe([p.name, p.note], p, p.name), popup)
        .addTo(this.groups.places);
    }
    this.nameSites();
  }

  /** Writes the names of the large places, as long as they do not cover each other. */
  private nameSites = () => {
    if (this.gone) return; // places can arrive in the same moment
    this.groups.names.clearLayers();
    const taken: { x: number; y: number; w: number }[] = [];
    for (const s of this.named) {
      const at = toLatLng(s.x, s.y);
      const { x, y } = this.map.latLngToContainerPoint(at);
      const w = 24 + s.title.length * 7;
      if (taken.some((t) => Math.abs(t.y - y) < 24 && x < t.x + t.w && t.x < x + w)) continue;
      taken.push({ x, y, w });
      L.tooltip({ permanent: true, direction: "right", offset: [8, 0], className: "site-name" }).setLatLng(at).setContent(text(s.title)).addTo(this.groups.names);
    }
    // Icons would cover the whole map when it is seen from far away.
    this.map.getContainer().classList.toggle("far", this.map.getZoom() < -3.4);
    for (const p of this.towns) {
      const at = toLatLng(p.x, p.y);
      const { x, y } = this.map.latLngToContainerPoint(at);
      const w = 10 + p.name.length * 8;
      if (taken.some((t) => Math.abs(t.y - y) < 20 && x - w / 2 < t.x + t.w && t.x < x + w / 2)) continue;
      taken.push({ x: x - w / 2, y, w });
      L.tooltip({ permanent: true, direction: "center", className: `town-name ${p.kind}` }).setLatLng(at).setContent(text(p.name)).addTo(this.groups.names);
    }
  };

  /** A lap in parts: where it won time against another one, and where it lost some. */
  setGains(parts: { points: XY[]; gain: number }[]): void {
    this.groups.gains.clearLayers();
    for (const [weight, opacity] of [[9, 0.95], [5, 1]] as const)
      for (const { points, gain } of parts) {
        const color = weight === 9 ? "var(--surface)" : Math.abs(gain) < 0.005 ? "var(--ink-soft)" : gain > 0 ? "var(--series-1)" : "var(--series-2)";
        L.polyline(points.map((p) => toLatLng(p.x, p.y)), { pane: "trail", color, weight, opacity, interactive: false }).addTo(this.groups.gains);
      }
  }

  /** Places with problems: the larger the circle, the more happened there. */
  setProblems(places: (XY & { size: number; lines: string[] })[]): void {
    this.groups.problems.clearLayers();
    for (const p of [...places].reverse()) {
      const box = document.createElement("div");
      for (const [i, line] of p.lines.entries()) {
        const row = document.createElement(i ? "div" : "strong");
        row.textContent = line;
        box.append(row);
      }
      L.circleMarker(toLatLng(p.x, p.y), { pane: "trail", radius: 4 + 14 * Math.sqrt(p.size), color: "#fff", weight: 1.5, fillColor: "#c2410c", fillOpacity: 0.45 + 0.4 * p.size, bubblingMouseEvents: false })
        .bindPopup(box)
        .addTo(this.groups.problems);
    }
  }

  /** Marks one place on the track, and the place of a second drive at the same time. */
  setCursor(p: XY | null, other?: XY | null): void {
    this.groups.cursor.clearLayers();
    const dot = (at: XY, color: string) => L.circleMarker(toLatLng(at.x, at.y), { pane: "route", radius: 8, color: "#fff", weight: 3, fillColor: color, fillOpacity: 1, interactive: false }).addTo(this.groups.cursor);
    if (other) dot(other, "var(--series-3)");
    if (p) dot(p, "var(--series-2)");
  }

  /** Start, finish and the point in between of a challenge, with their real size. */
  setCourse(c: { start: XY | null; via: XY | null; end: XY | null; radiusM: number }): void {
    this.groups.course.clearLayers();
    const parts: [XY | null, string, string, number][] = [[c.start, "Start", "#1d7a43", 1], [c.via, "In between", "#0b5cad", 2], [c.end, "Finish", "#b3261e", 1]];
    const line = [c.start, c.via, c.end].flatMap((p) => (p ? [toLatLng(p.x, p.y)] : []));
    if (line.length > 1) L.polyline(line, { pane: "route", color: "var(--ink)", weight: 2, dashArray: "2 9", interactive: false }).addTo(this.groups.course);
    for (const [p, name, color, factor] of parts) {
      if (!p) continue;
      const at = toLatLng(p.x, p.y);
      L.circle(at, { pane: "route", radius: c.radiusM * factor, color, weight: 2, fillOpacity: 0.25, interactive: false }).addTo(this.groups.course);
      L.circleMarker(at, { pane: "route", radius: 6, color: "#fff", weight: 2, fillColor: color, fillOpacity: 1, interactive: false }).addTo(this.groups.course);
      L.tooltip({ permanent: true, direction: "right", offset: [8, 0], className: "site-name" }).setLatLng(at).setContent(text(name)).addTo(this.groups.course);
    }
  }

  setRoute(stops: XY[], legs: { method: string; coordinates: [number, number][] | null }[], selected: number | null, onSelect?: (i: number) => void, onMove?: (i: number, p: XY) => void): void {
    this.groups.route.clearLayers();
    for (const leg of legs) {
      if (!leg.coordinates) continue;
      const road = leg.method === "road_graph";
      // A dashed line is only a direction, a solid one follows known roads.
      L.polyline(leg.coordinates.map(([x, y]) => toLatLng(x, y)), { pane: "route", color: "var(--sign)", weight: road ? 5 : 3, dashArray: road ? undefined : "2 9", lineCap: "round", interactive: false }).addTo(this.groups.route);
    }
    stops.forEach((s, i) => {
      const el = document.createElement("div");
      el.className = "stop-marker";
      el.style.cssText = `width:28px;height:28px;${i === selected ? "background:#f2a600" : ""}`;
      el.textContent = String(i + 1);
      const m = L.marker(toLatLng(s.x, s.y), { icon: L.divIcon({ html: el, className: "", iconSize: [28, 28] }), draggable: !!onMove, title: `Stop ${i + 1}`, alt: `Stop ${i + 1}` }).addTo(this.groups.route);
      if (onSelect) m.on("click", () => onSelect(i));
      if (onMove) m.on("dragend", () => onMove(i, fromLatLng(m.getLatLng())));
    });
  }

  setVehicles(list: VehicleMarker[], onSelect?: (id: string) => void): void {
    const seen = new Set<string>();
    for (const v of list) {
      seen.add(v.id);
      let m = this.markers.get(v.id);
      if (!m) {
        m = L.marker(toLatLng(v.position.x, v.position.y), { icon: L.divIcon({ html: vehicleElement(), className: "vehicle-marker", iconSize: undefined }), riseOnHover: true }).addTo(this.groups.vehicles);
        if (onSelect) m.on("click", () => onSelect(v.id));
        this.markers.set(v.id, m);
      }
      m.setLatLng(toLatLng(v.position.x, v.position.y));
      m.setZIndexOffset(v.own ? 1000 : v.current ? 500 : 0);
      const el = m.getElement();
      if (el) paintVehicle(el, v);
    }
    for (const [id, m] of this.markers)
      if (!seen.has(id)) {
        m.remove();
        this.markers.delete(id);
      }
  }
}

function escapeHtml(s: string): string {
  const el = document.createElement("span");
  el.textContent = s;
  return el.innerHTML;
}

function text(s: string): HTMLElement {
  const el = document.createElement("span");
  el.textContent = s;
  return el;
}

function vehicleElement(): HTMLElement {
  const wrap = document.createElement("div");
  wrap.style.display = "contents";
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "-15 -15 30 30");
  svg.setAttribute("class", "arrow");
  svg.appendChild(document.createElementNS(ns, "path"));
  const plate = document.createElement("div");
  plate.className = "plate";
  plate.append(document.createElement("span"), document.createElement("small"));
  wrap.append(svg, plate);
  return wrap;
}

function paintVehicle(el: HTMLElement, v: VehicleMarker): void {
  el.classList.toggle("old", !v.current);
  el.setAttribute("aria-label", `${v.name}, ${v.detail}`);
  const path = el.querySelector("path");
  if (path) {
    path.setAttribute("d", v.headingDeg === null ? "M0-9a9 9 0 1 0 .01 0z" : "M13 0-9 9.500-4 0-9-9.500z");
    path.setAttribute("transform", `rotate(${v.headingDeg === null ? 0 : headingToCss(v.headingDeg)})`);
    path.setAttribute("fill", v.own ? "#f2a600" : "#0b5cad");
    path.setAttribute("stroke", v.own ? "#17232d" : "#fff");
    path.setAttribute("stroke-width", "2");
    path.setAttribute("stroke-linejoin", "round");
  }
  const [name, detail] = [el.querySelector(".plate span"), el.querySelector("small")];
  if (name) name.textContent = v.name;
  if (detail) detail.textContent = v.detail;
}

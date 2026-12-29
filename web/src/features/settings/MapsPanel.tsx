import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useApp } from "../../app/context";
import { Button, Dialog, Input, Panel, Table, useFeedback } from "../../components/ui";
import { call, pb, query } from "../../lib/api";
import { useCollection } from "../../lib/data";
import { num } from "../../lib/format";
import type { ControlPoint, LiveState, MapDataset, RouteGraph, World } from "../../types";

const calibration = { "": "Not calibrated", none: "Not calibrated", approximate: "Approximate, accuracy unknown", validated: "Checked" };

export function MapsPanel() {
  const { company, can } = useApp();
  const { say, fail, confirm } = useFeedback();
  const client = useQueryClient();
  const maps = useCollection<MapDataset>("map_datasets", company.id);
  const graphs = useCollection<RouteGraph>("route_graphs", company.id);
  const worlds = useCollection<World>("worlds", company.id, { live: false });
  const worldFile = useRef<HTMLInputElement>(null);
  const [importing, setImporting] = useState(false);
  const [adding, setAdding] = useState<"map" | "roads" | null>(null);
  const [calibrating, setCalibrating] = useState<MapDataset | null>(null);
  const done = () => {
    setAdding(null);
    setCalibrating(null);
    void client.invalidateQueries({ queryKey: ["collection"] });
  };
  const clearDriven = async () => {
    if (!(await confirm({ title: "Clear the driven roads?", body: "The roads that your members have drawn by driving disappear from the map for everybody. Trips are kept.", action: "Clear roads" }))) return;
    try {
      await call("POST", "/map/driven/clear", { company: company.id });
      client.removeQueries({ queryKey: ["driven", company.id] });
      say("Driven roads cleared");
    } catch (e) {
      fail(e);
    }
  };
  const importWorld = async (file: File | undefined) => {
    if (!file) return;
    setImporting(true);
    try {
      const r = await call<{ name: string; images: number; sites: number }>("POST", `/worlds/import${query({ company: company.id })}`, file);
      say(`${r.name} imported: ${num(r.images)} map images and ${num(r.sites)} production sites`);
      done();
    } catch (e) {
      fail(e);
    }
    setImporting(false);
    if (worldFile.current) worldFile.current.value = "";
  };
  const remove = async (collection: string, id: string, name: string) => {
    if (!(await confirm({ title: `Delete ${name}?`, body: "Routes stay, but may lose their road distances.", action: "Delete" }))) return;
    try {
      await pb.collection(collection).delete(id);
      say("Deleted");
      done();
    } catch (e) {
      fail(e);
    }
  };
  return (
    <div id="maps">
      <Panel title="Maps and roads" actions={can.manage && <div className="flex flex-wrap gap-2"><input ref={worldFile} type="file" accept=".zip,application/zip" aria-label="World file" className="sr-only" tabIndex={-1} onChange={(e) => void importWorld(e.target.files?.[0])} /><Button tone="primary" busy={importing} onClick={() => worldFile.current?.click()}>Import world file</Button><Button onClick={() => setAdding("map")}>Add map image</Button><Button onClick={() => setAdding("roads")}>Add roads</Button></div>}>
        <p className="text-soft">Roads appear on the map by themselves as your members drive them. A world file adds the map, points of interest, all production sites and bus stops in one step. You can add single map images as well: calibrated images are shown together. Use only images and road data that you made or are allowed to use.</p>
        {can.manage && (
          <Button tone="remove" className="mt-1 px-0" onClick={() => void clearDriven()}>
            Clear the driven roads
          </Button>
        )}
        {(!!maps.data?.length || !!graphs.data?.length || !!worlds.data?.length) && (
          <div className="mt-3">
            <Table caption="Maps and roads" head={["Name", "Kind", "Source and license", "Accuracy", ""]}>
              {worlds.data?.map((w) => (
                <tr key={w.id}>
                  <td><strong>{w.name}</strong>{w.version && <span className="block text-sm text-soft">Version {w.version}</span>}</td>
                  <td>World</td>
                  <td>{w.source}, {w.license}</td>
                  <td>{num(maps.data?.filter((m) => m.world === w.id).length ?? 0)} map images, {num(w.siteCount)} sites, {num(w.cargoCount)} kinds of cargo{graphs.data?.some((g) => g.world === w.id) ? ", roads" : ""}</td>
                  <td className="text-right">{can.manage && <Button tone="remove" onClick={() => void remove("worlds", w.id, w.name)}>Delete</Button>}</td>
                </tr>
              ))}
              {maps.data?.filter((m) => !m.world).map((m) => (
                <tr key={m.id}>
                  <td><strong>{m.name}</strong></td>
                  <td>Image</td>
                  <td>{m.source}, {m.license}</td>
                  <td>{calibration[m.calibrationState]}{m.residualM !== null && `, about ${num(m.residualM, 1)} m off`}</td>
                  <td className="text-right whitespace-nowrap">{can.manage && <><Button tone="quiet" onClick={() => setCalibrating(m)}>Calibrate</Button><Button tone="remove" onClick={() => void remove("map_datasets", m.id, m.name)}>Delete</Button></>}</td>
                </tr>
              ))}
              {graphs.data?.filter((g) => !g.world).map((g) => (
                <tr key={g.id}>
                  <td><strong>{g.name}</strong></td>
                  <td>Roads</td>
                  <td>{g.source}, {g.license}</td>
                  <td>{num(g.nodeCount)} points, {num(g.edgeCount)} connections</td>
                  <td className="text-right">{can.manage && <Button tone="remove" onClick={() => void remove("route_graphs", g.id, g.name)}>Delete</Button>}</td>
                </tr>
              ))}
            </Table>
          </div>
        )}
      </Panel>
      <Dialog title={adding === "map" ? "Add map image" : "Add roads"} open={!!adding} onClose={() => setAdding(null)}>
        {adding && <Upload kind={adding} onDone={(m) => { done(); if (m) setCalibrating(m); }} />}
      </Dialog>
      <Dialog title={`Calibrate ${calibrating?.name ?? ""}`} open={!!calibrating} onClose={() => setCalibrating(null)} wide>
        {calibrating && <Calibrate map={calibrating} onDone={done} />}
      </Dialog>
    </div>
  );
}

function Upload({ kind, onDone }: { kind: "map" | "roads"; onDone: (map?: MapDataset) => void }) {
  const { company } = useApp();
  const { say, fail } = useFeedback();
  const [f, setF] = useState({ name: "", source: "", license: "", attribution: "" });
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const save = async () => {
    if (!file) return;
    setBusy(true);
    try {
      if (kind === "map") {
        const bitmap = await createImageBitmap(file).catch(() => {
          throw new Error("This file is not a readable image.");
        });
        const map = await pb.collection("map_datasets").create<MapDataset>({ ...f, company: company.id, kind: "image", image: file, widthPx: bitmap.width, heightPx: bitmap.height });
        bitmap.close();
        say("Map added");
        onDone(map);
      } else {
        let graph: unknown;
        try {
          graph = JSON.parse(await file.text());
        } catch (cause) {
          throw new Error("This file is not valid JSON.", { cause });
        }
        await call("POST", "/route-graphs", { company: company.id, name: f.name, source: f.source, license: f.license, version: "", graph });
        say("Roads added");
        onDone();
      }
    } catch (e) {
      fail(e);
      setBusy(false);
    }
  };
  return (
    <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void save(); }}>
      <Input label="File" type="file" required accept={kind === "map" ? "image/png,image/jpeg,image/webp" : "application/json,.json"} hint={kind === "map" ? "PNG, JPEG or WebP, up to 40 MB. Do not use files extracted from the game." : "JSON with nodes and edges, described in the map import guide."} onChange={(e) => setFile(e.target.files?.[0] ?? null)} className="py-1.5" />
      <Input label="Name" required maxLength={80} value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
      <Input label="Source" required maxLength={300} hint="Who made it, or where it comes from." value={f.source} onChange={(e) => setF({ ...f, source: e.target.value })} />
      <Input label="License" required maxLength={200} hint="For example: own work, or CC BY 4.0." value={f.license} onChange={(e) => setF({ ...f, license: e.target.value })} />
      {kind === "map" && <Input label="Credit shown on the map" maxLength={300} value={f.attribution} onChange={(e) => setF({ ...f, attribution: e.target.value })} />}
      <Button tone="primary" type="submit" busy={busy}>{kind === "map" ? "Add map" : "Add roads"}</Button>
    </form>
  );
}

function Calibrate({ map, onDone }: { map: MapDataset; onDone: () => void }) {
  const { company, user } = useApp();
  const { say, fail } = useFeedback();
  const live = useCollection<LiveState>("live_vehicle_states", company.id);
  const [points, setPoints] = useState<ControlPoint[]>(map.calibrationPoints ?? []);
  const [url, setUrl] = useState("");
  const [busy, setBusy] = useState(false);
  const here = live.data?.find((s) => s.driver === user.id)?.position;
  useEffect(() => {
    let active = true;
    pb.files.getToken().then((token) => active && setUrl(pb.files.getURL(map, map.image, { token })), fail);
    return () => {
      active = false;
    };
  }, [map, fail]);
  const set = (i: number, change: Partial<ControlPoint>) => setPoints(points.map((p, n) => (n === i ? { ...p, ...change } : p)));
  const save = async () => {
    setBusy(true);
    try {
      const m = await pb.collection("map_datasets").update<MapDataset>(map.id, { calibrationPoints: points });
      say(m.residualM === null ? "Calibration saved. A fourth point shows how accurate it is." : `Calibration saved, about ${num(m.residualM, 1)} m off`);
      onDone();
    } catch (e) {
      fail(e);
      setBusy(false);
    }
  };
  return (
    <div className="grid gap-4">
      <p>Stop your vehicle at a place you can find on the image. Click that place, then use your position. Repeat this at three or more places that are far apart and not on one line. From four points on, the accuracy is checked.</p>
      <div className="relative max-h-[45dvh] overflow-auto rounded border border-line">
        <div className="relative w-max">
          {url && (
            // Pointer only: the same points can be typed in the table below.
            <img src={url} alt="Map to calibrate" className="block max-w-none cursor-crosshair" style={{ width: Math.min(map.widthPx, 1600) }} onClick={(e) => {
              const box = e.currentTarget.getBoundingClientRect();
              const k = map.widthPx / box.width;
              setPoints([...points, { px: Math.round((e.clientX - box.left) * k), py: Math.round((e.clientY - box.top) * k), x: Math.round(here?.x ?? 0), y: Math.round(here?.y ?? 0) }]);
            }} />
          )}
          {points.map((p, i) => (
            <span key={i} aria-hidden className="stop-marker absolute size-6 -translate-x-1/2 -translate-y-1/2" style={{ left: `${(p.px / map.widthPx) * 100}%`, top: `${(p.py / map.heightPx) * 100}%` }}>{i + 1}</span>
          ))}
        </div>
      </div>
      {points.length > 0 && (
        <Table caption="Calibration points" head={["Point", "Image X", "Image Y", "Game X (m)", "Game Y (m)", ""]}>
          {points.map((p, i) => (
            <tr key={i}>
              <td>{i + 1}</td>
              {(["px", "py", "x", "y"] as const).map((k) => (
                <td key={k}><input type="number" aria-label={`Point ${i + 1} ${k}`} value={p[k]} onChange={(e) => set(i, { [k]: Number(e.target.value) })} className="w-24 rounded border border-line bg-surface px-2 py-1" /></td>
              ))}
              <td className="whitespace-nowrap">
                {here && <Button tone="quiet" onClick={() => set(i, { x: here.x, y: here.y })}>Use my position</Button>}
                <Button tone="remove" onClick={() => setPoints(points.filter((_, n) => n !== i))}>Remove</Button>
              </td>
            </tr>
          ))}
        </Table>
      )}
      <Button tone="primary" busy={busy} disabled={points.length === 1} onClick={() => void save()}>Save calibration</Button>
    </div>
  );
}

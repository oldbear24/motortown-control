import { crc32 } from "node:zlib";

/** Writes a zip file without compression. */
function zip(files: Record<string, Buffer>): Buffer {
  const local: Buffer[] = [];
  const central: Buffer[] = [];
  let offset = 0;
  for (const [name, data] of Object.entries(files)) {
    const n = Buffer.from(name);
    const common = Buffer.alloc(26);
    common.writeUInt16LE(20, 0); // version
    common.writeUInt32LE(crc32(data), 10);
    common.writeUInt32LE(data.length, 14);
    common.writeUInt32LE(data.length, 18);
    common.writeUInt16LE(n.length, 22);
    local.push(Buffer.from("PK\x03\x04", "latin1"), common, n, data);
    const rest = Buffer.alloc(14);
    rest.writeUInt32LE(offset, 10);
    central.push(Buffer.from("PK\x01\x02", "latin1"), Buffer.from([20, 0]), common, rest, n);
    offset += 30 + n.length + data.length;
  }
  const directory = Buffer.concat(central);
  const end = Buffer.alloc(18);
  const count = Object.keys(files).length;
  end.writeUInt16LE(count, 4);
  end.writeUInt16LE(count, 6);
  end.writeUInt32LE(directory.length, 8);
  end.writeUInt32LE(offset, 12);
  return Buffer.concat([...local, directory, Buffer.from("PK\x05\x06", "latin1"), end]);
}

/** A world file with fictional places around the simulated drive, which takes place 50 km from the origin. */
export function world(picture: Buffer): Buffer {
  const of = (n: number, ...ids: string[]) => ({ of: ids, n });
  const data = {
    format: 2, name: "Test Island", version: "1", source: "Own drawing", license: "Own work", attribution: "Drawn for a test",
    images: [{ file: "west.png", widthPx: 1360, heightPx: 860, minX: 47_000, minY: 47_000, maxX: 50_000, maxY: 53_000 }, { file: "east.png", widthPx: 1360, heightPx: 860, minX: 50_000, minY: 47_000, maxX: 53_000, maxY: 53_000 }],
    cargos: [{ id: "Ore", name: "Iron Ore", massKg: 1000 }, { id: "Coal", name: "Coal" }, { id: "Coil", name: "Steel Coil" }],
    sites: [
      { id: "mine", name: "North Mine", kind: "Mine", x: 50_500, y: 49_000, recipes: [{ out: [of(1, "Ore")], seconds: 60 }] },
      { id: "coal", name: "Coal Pit", kind: "Mine", x: 48_000, y: 49_000, recipes: [{ out: [of(1, "Coal")], seconds: 60 }] },
      { id: "ramp", name: "Ore Ramp", kind: "Drop", x: 51_000, y: 51_000, accepts: ["Ore"], feeds: ["mill"] },
      { id: "mill", name: "Steel Mill", kind: "Mill", x: 51_050, y: 51_050, recipes: [{ in: [of(20, "Ore"), of(30, "Coal")], out: [of(1, "Coil")], seconds: 120 }] },
    ],
    stops: [{ name: "Town Hall", x: 50_100, y: 50_100 }],
    places: [{ kind: "town", name: "Newport", x: 50_200, y: 50_200 }, { kind: "fuel", name: "Harbour fuel", x: 50_300, y: 49_800, note: "Diesel" }, { kind: "house", name: "Cottage", x: 49_500, y: 50_300 }],
  };
  return zip({ "world.json": Buffer.from(JSON.stringify(data)), "west.png": picture, "east.png": picture });
}

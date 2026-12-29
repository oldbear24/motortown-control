type Kind = "delivery" | "income" | "fuel" | "road" | "repair" | "other";

/** What a vehicle earned and cost, from the balance of its drivers. */
export interface Account {
  /** Empty when the drives are not linked to a vehicle of the fleet. */
  vehicle: string;
  model: string;
  trips: number;
  distanceM: number;
  /** Trips with a visible balance, their distance and their time. */
  moneyTrips: number;
  moneyM: number;
  moneyS: number;
  /** Null when the balance was never visible. */
  money: Record<Kind, number> | null;
}
export interface Accounts {
  vehicles: Account[];
  stations: { place: string; electric: boolean; visits: number; paid: number; amount: number; last: number; lastAt: string }[];
  latest: { id: string; at: string; driver: string; vehicle: string; model: string; kind: Kind; amount: number; fuelL: number | null; energyKwh: number | null; place: string }[];
}

export const kindText: Record<Kind, [text: string, sign: "+" | "−"]> = {
  delivery: ["Delivery", "+"], income: ["Other income", "+"], fuel: ["Fuel", "−"], road: ["Toll or fine", "−"], repair: ["Repair", "−"], other: ["Other purchase", "−"],
};

export const income = (a: Account) => (a.money ? a.money.delivery + a.money.income : null);
/** Costs that surely belong to the vehicle, or all of them. */
export const costs = (a: Account, all: boolean) => (a.money ? a.money.fuel + a.money.road + a.money.repair + (all ? a.money.other : 0) : null);
export const profit = (a: Account, all: boolean) => (a.money ? (income(a) ?? 0) - (costs(a, all) ?? 0) : null);
export const profitPerHour = (a: Account, all: boolean) => {
  const p = profit(a, all);
  return p === null || a.moneyS < 600 ? null : (p / a.moneyS) * 3600;
};

import type { VehicleRef } from "../types";

/** The number of a vehicle in the list of its owner. Zero and negative IDs belong to vehicles that nobody owns, such as rented ones. */
export const vehicleNumber = (ref?: VehicleRef | null) => (Number(ref?.gameId) > 0 ? (ref?.gameId ?? "") : "");

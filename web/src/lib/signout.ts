import { pb } from "./api";
import { disablePush } from "./push";

/** Signs out. The next person at this device must not get the notifications of this one. */
export async function signOut(): Promise<void> {
  await Promise.race([disablePush().catch(() => undefined), new Promise((done) => setTimeout(done, 2000))]);
  pb.authStore.clear();
}

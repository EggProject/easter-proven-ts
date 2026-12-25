import { shared } from "./shared-object";

export function giveImported(): { price: number } {
  return shared;
}

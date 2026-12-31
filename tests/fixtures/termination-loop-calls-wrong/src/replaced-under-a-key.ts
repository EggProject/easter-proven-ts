// A write under a name that is not known can replace every member of the module.
import * as members from "./replaced-members";
import { member } from "./replaced-members";
const list: number[] = [1];
const key: string = ["mem", "ber"].join("");
(members as Record<string, unknown>)[key] = (): void => {
  list.push(1);
};
export function callsByKey(): number {
  for (const _ of list) {
    member();
  }
  return 1;
}

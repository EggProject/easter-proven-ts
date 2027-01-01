// Only one member of the module gets another value, and the new one adds nothing.
import * as shapes from "./shapes";
import { kept, Kept, replaced } from "./shapes";
const list: number[] = [1];
let calls = 0;
(shapes as { replaced: unknown }).replaced = (): void => {
  calls = 1;
};
export function callsAll(): number {
  for (const _ of list) {
    kept();
    new Kept();
    replaced();
  }
  return calls;
}

// In JavaScript for CommonJS a write to the object of a module changes what the import of a name reads.
import * as shapes from "./replaced-shapes";
import { byName, ByAssignment, byDefinition, byCopy } from "./replaced-shapes";
const list: number[] = [1];
function grow(): void {
  list.push(1);
}
class Growing {
  public constructor() {
    list.push(1);
  }
}
(shapes as { byName: unknown }).byName = grow;
(shapes as { ByAssignment: unknown }).ByAssignment = Growing;
Object.defineProperty(shapes, "byDefinition", { value: grow });
Object.assign(shapes, { byCopy: grow });
export function callsByName(): number {
  for (const _ of list) {
    byName();
  }
  return 1;
}
export function callsByAssignment(): number {
  for (const _ of list) {
    new ByAssignment();
  }
  return 1;
}
export function callsByDefinition(): number {
  for (const _ of list) {
    byDefinition();
  }
  return 1;
}
export function callsByCopy(): number {
  for (const _ of list) {
    byCopy();
  }
  return 1;
}

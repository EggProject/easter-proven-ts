// console.log of Node.js calls the method that an object has for inspect, and this one logs the object again.
import { inspect } from "node:util";
export class Item {
  [inspect.custom](): string {
    console.log(this);
    return "item";
  }
}

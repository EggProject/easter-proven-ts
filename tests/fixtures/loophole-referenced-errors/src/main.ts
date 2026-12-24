import { read } from "../shop/out/read";

export function use(): number {
  return read({ price: 1 }, { value: 5 });
}

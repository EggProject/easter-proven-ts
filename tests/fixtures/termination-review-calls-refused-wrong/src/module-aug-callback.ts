import * as prices from "./module-aug-callback-a"; const box: { value: typeof prices } = { value: prices }; export function read(): number { return Object.is(box.value, prices) ? read() : 1; }

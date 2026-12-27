import { all } from "./exported-holder-changed";
export function runExportedHolderChanged(other: { price: number }): void { all.box.price = -1; }

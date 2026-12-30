import { counted, shouted, sizeOf, timeOf } from "./check-before-the-module-ran.mjs";

// This module runs first, while the functions of the other one are only declared.
export const shown: string = `${sizeOf({ size: 1 })} ${counted([1])} ${timeOf(new Date(5))} ${shouted("TEA")}`;

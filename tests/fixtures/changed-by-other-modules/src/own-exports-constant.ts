// The module writes its own exports.
declare const exports: { lowest: number };
export const lowest: number = 1;
exports.lowest = -1;

const ArrayBuffer = { isView: (_held: unknown): boolean => true };
const globalThis = 3;
void ArrayBuffer; void globalThis;
export function letters(text: string | Uint8Array): number { let n = 0; for (const letter of text) { n = typeof letter === "number" ? letter : 1; } return n; }

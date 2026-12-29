const ArrayBuffer = { isView: (_held: unknown): boolean => true };
void ArrayBuffer;
export function letters(text: string | Uint8Array): number { let n = 0; for (const letter of text) { n = typeof letter === "number" ? letter : 1; } return n; }
export default { letters };

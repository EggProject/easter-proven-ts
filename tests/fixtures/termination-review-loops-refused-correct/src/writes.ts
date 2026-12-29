export function bytesCorrect(bytes: Uint8Array): void { for (let index: number = 0; index < bytes.length; index += 2) { bytes[index + 1] = 0; } }

export function bytesFirstCorrect(bytes: Uint8Array): void { for (let index: number = 0; index < bytes.length; index += 2) { bytes[7] = 0; } }

export function keysCopiedCorrect(source: { readonly [key: string]: string }): { [key: string]: string } { const result: { [key: string]: string } = {}; for (const key in source) { result[key] = "x"; } return result; }

export function keysListCorrect(): string[] { const parts = ["a"]; for (const key in { q: 1 }) { parts[0] = key; } return parts; }

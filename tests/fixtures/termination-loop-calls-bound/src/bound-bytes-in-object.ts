// A method of the library that is bound to one object and called on another one.
export function boundOfBytes(bytes: Uint8Array): void { const tools = { set: bytes.set.bind(bytes) }; for (let index = 0; index < (bytes[0] ?? 0); index++) { tools.set([index + 2], 0); } }
export const probe = (): void => boundOfBytes(new Uint8Array([1]));

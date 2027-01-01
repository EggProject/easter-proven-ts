// Object.assign gives the error the walked list, and catch reads it back.
export function run(names: string[]): void {
  try {
    throw Object.assign(new Error("a"), { names });
  } catch (caught) {
    const held = caught as { readonly names: string[] };
    for (const name of names) {
      held.names.push(name);
    }
  }
}

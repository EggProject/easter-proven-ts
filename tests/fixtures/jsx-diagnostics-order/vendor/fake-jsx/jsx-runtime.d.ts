export declare namespace JSX {
  type Element = { readonly tag: string };
  interface IntrinsicElements {
    li: { readonly children?: unknown };
    input: { readonly onChange?: (value: string) => void };
  }
}
export declare function jsx(type: unknown, properties: unknown): JSX.Element;
export declare function jsxs(type: unknown, properties: unknown): JSX.Element;

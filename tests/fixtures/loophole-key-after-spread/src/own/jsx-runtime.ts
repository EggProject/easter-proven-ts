export declare namespace JSX {
  type Element = string;
  interface IntrinsicElements {
    p: object;
  }
  interface IntrinsicAttributes {
    key?: string;
  }
}

export function jsx(type: string): string {
  return type;
}

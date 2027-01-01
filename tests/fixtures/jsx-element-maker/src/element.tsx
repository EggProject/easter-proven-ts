/** @jsxRuntime classic */
/** @jsx own.make */
export namespace own {
  export function make(name: string, _properties: null): string {
    return name;
  }
  export namespace JSX {
    export type Element = string;
    export interface IntrinsicElements {
      p: Record<string, never>;
    }
  }
}

export function size(): number {
  const text: string = <p />;
  return text.length;
}

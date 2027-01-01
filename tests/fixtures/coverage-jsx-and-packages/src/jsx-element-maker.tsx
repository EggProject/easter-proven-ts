/** @jsxRuntime classic */
/** @jsx own.make */
export namespace own {
  export function make(_name: string, _properties: null): null {
    return null;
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

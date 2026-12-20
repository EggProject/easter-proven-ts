import type { JSX } from "fake-jsx/jsx-runtime";
import type { Owned } from "@easter-proven-ts/types";

function remember<Callback>(callback: Owned<Callback>): Callback {
  return callback;
}

export const Field = (): JSX.Element => {
  const changed = remember((value: string): void => {
    console.log(value);
  });
  return <input onChange={changed} />;
};

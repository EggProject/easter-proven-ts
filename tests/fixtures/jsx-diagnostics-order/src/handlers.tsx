import type { JSX } from "fake-jsx/jsx-runtime";

function remember<Callback>(callback: Callback): Callback {
  return callback;
}

export const Field = (): JSX.Element => {
  const changed = remember((value: string): void => {
    console.log(value);
  });
  return <input onChange={changed} />;
};

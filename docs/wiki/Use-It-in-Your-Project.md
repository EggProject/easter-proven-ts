How the plugin runs under Node.js, Vite, React and Next.js. Each section describes a project in [examples](https://github.com/EggProject/easter-proven-ts/tree/main/examples) that the CI builds, runs and breaks on purpose.

Every setup has the same `tsconfig.json` entry, see [Getting started](https://github.com/EggProject/easter-proven-ts/wiki/Getting-Started#configure), and a build script that starts with `ttsc check` or is `ttsc build --emit`. [Vite](https://vite.dev/guide/features), [esbuild](https://esbuild.github.io/content-types/) and [Node.js](https://nodejs.org/api/typescript.html) remove types without checking them, so a build without `ttsc` can pass and prove nothing.

| Project                                                                                        | Build script               | With a broken condition            |
| ---------------------------------------------------------------------------------------------- | -------------------------- | ---------------------------------- |
| [node-cli](https://github.com/EggProject/easter-proven-ts/tree/main/examples/node-cli)         | `ttsc build --emit`        | `ttsc check` ends with exit code 2 |
| [vanilla-vite](https://github.com/EggProject/easter-proven-ts/tree/main/examples/vanilla-vite) | `ttsc check && vite build` | `vite build` ends with exit code 1 |
| [react-vite](https://github.com/EggProject/easter-proven-ts/tree/main/examples/react-vite)     | `ttsc check && vite build` | `vite build` ends with exit code 1 |
| [nextjs](https://github.com/EggProject/easter-proven-ts/tree/main/examples/nextjs)             | `ttsc check && next build` | `ttsc check` ends with exit code 2 |

**`ttsc check` of a project with React ends with exit code 2 at the moment, also for right code.** The plugin has to prove that every call ends, and it does not read the code of packages yet ([#47](https://github.com/EggProject/easter-proven-ts/issues/47)). So each call of a hook such as `useState`, `createRoot` and each JSX element is `CP200`: 12 messages in react-vite and 3 in nextjs. The projects without React pass.

## Vite

`@ttsc/unplugin/vite` runs the plugin on every TypeScript module inside the Vite build:

```ts
import { defineConfig } from "vite";
import path from "node:path";
import ttsc from "@ttsc/unplugin/vite";

export default defineConfig({
  plugins: [ttsc()],
  resolve: { alias: { "@": path.join(import.meta.dirname, "src") } },
});
```

The line `resolve` is needed only for imports such as `@/cart`. TypeScript does not read it in `ttsc check`, so [tsconfig.json](https://github.com/EggProject/easter-proven-ts/blob/main/examples/vanilla-vite/tsconfig.json) names the same folder:

```json
    "paths": { "@/*": ["./src/*"] },
```

With React, `ttsc()` stands before `react()`, because the plugin has to see the types before they are removed:

```ts
  plugins: [ttsc(), react()],
```

## Next.js

`withTtsc` runs the plugin inside `next build`. Next.js also writes a plugin entry of its own into the `tsconfig.json` it uses, and ttsc rejects that entry because it has no `transform`. So Next.js gets a second file:

```js
const nextConfiguration = {
  reactStrictMode: true,
  typescript: { tsconfigPath: "tsconfig.next.json" },
};
```

```js
export default withTtsc(nextConfiguration);
```

[tsconfig.next.json](https://github.com/EggProject/easter-proven-ts/blob/main/examples/nextjs/tsconfig.next.json) extends `tsconfig.json` and replaces the `plugins` entry.

## Code that the frameworks ask for

- **An attribute of an element is an argument of its component.** Write the condition types into the properties, and every `<CartLine price={...} />` is proven against them, as [cart-line.tsx](https://github.com/EggProject/easter-proven-ts/blob/main/examples/react-vite/src/cart-line.tsx) does. An attribute of a tag such as `<input>` is not proven ([#36](https://github.com/EggProject/easter-proven-ts/issues/36)).
- **The state of React is a value from a package.** `useState<PositiveInteger>(2)` is proven for what goes in. What comes out needs a guard, as in [application.tsx](https://github.com/EggProject/easter-proven-ts/blob/main/examples/react-vite/src/application.tsx).
- **An event handler runs later.** An object it captures cannot be used outside the handler afterwards. Look an element up inside the handler, as [main.ts](https://github.com/EggProject/easter-proven-ts/blob/main/examples/vanilla-vite/src/main.ts) does.
- **An `async` route handler** reads the request before its first `await`, as [route.ts](https://github.com/EggProject/easter-proven-ts/blob/main/examples/nextjs/app/api/total/route.ts) does.

A `ContractViolation` names the line of the source, for example `src/main.ts:38`. The lines of the emitted file are others.

Sources: the `example.json` of each project with its commands and exit codes ([node-cli](https://github.com/EggProject/easter-proven-ts/blob/main/examples/node-cli/example.json), [vanilla-vite](https://github.com/EggProject/easter-proven-ts/blob/main/examples/vanilla-vite/example.json), [react-vite](https://github.com/EggProject/easter-proven-ts/blob/main/examples/react-vite/example.json), [nextjs](https://github.com/EggProject/easter-proven-ts/blob/main/examples/nextjs/example.json)), [the test that runs them](https://github.com/EggProject/easter-proven-ts/blob/main/tests/examples.test.mjs), [the emitted message](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/runtime-structural/expect.json).

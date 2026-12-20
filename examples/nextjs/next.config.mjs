import withTtsc from "@ttsc/unplugin/next";

// Next.js adds its editor plugin entry ({ "name": "next" }) to the tsconfig it uses; ttsc rejects plugin entries without "transform". Next therefore gets its own tsconfig, and ttsc keeps tsconfig.json.
const nextConfiguration = {
  reactStrictMode: true,
  typescript: { tsconfigPath: "tsconfig.next.json" },
};

// The withTtsc wrapper runs @easter-proven-ts/plugin on every TypeScript module, for both Turbopack (the default) and webpack.
export default withTtsc(nextConfiguration);

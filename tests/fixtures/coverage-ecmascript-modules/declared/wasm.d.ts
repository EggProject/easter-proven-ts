declare module "*.wasm" {
  const instance: WebAssembly.Module;
  export default instance;
}

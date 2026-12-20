"use strict";
const path = require("node:path");

/**
 * The ttsc descriptor of @ts-contracts/plugin: ttsc builds the Go source next to this file and runs it in the transform stage.
 * @param {import("ttsc").ITtscPluginFactoryContext} context - Where ttsc loaded this descriptor from.
 * @returns {import("ttsc").ITtscPlugin} The plugin.
 */
const createTsContractsPlugin = (context) => {
  return {
    hostInputHashes: {},
    name: "@ts-contracts/plugin",
    source: path.resolve(context.dirname, "go"),
    stage: "transform",
  };
};

module.exports = createTsContractsPlugin;

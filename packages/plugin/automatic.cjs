"use strict";
// In every project whose package.json lists the plugin, ttsc loads this file by
// itself (the field "ttsc" of our package.json), so the check runs also where
// the tsconfig does not name the plugin or sets "enabled": false. It has to be
// another file than plugin.cjs: ttsc leaves out the automatic entry when the
// tsconfig has an entry for the same file, also a disabled one. Both files
// name the same program, which ttsc runs once.
const createEasterProvenTsPlugin = require("./plugin.cjs");

module.exports = createEasterProvenTsPlugin;

// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import babelParser from "@babel/eslint-parser";

export const typescriptLanguageOptions = {
  parser: babelParser,
  parserOptions: {
    requireConfigFile: false,
    babelOptions: {
      configFile: false,
      babelrc: false,
      parserOpts: { plugins: ["typescript", "jsx"] },
    },
  },
};

export default [
  { ignores: ["dist/**"] },
  {
    files: ["**/*.{js,mjs,ts,tsx}"],
    rules: {
      curly: ["error", "all"],
      eqeqeq: "error",
      "no-debugger": "error",
      "no-duplicate-imports": "error",
      "no-unreachable": "error",
      "no-var": "error",
      "prefer-const": "error",
    },
  },
  {
    files: ["**/*.{ts,tsx}"],
    languageOptions: typescriptLanguageOptions,
  },
];

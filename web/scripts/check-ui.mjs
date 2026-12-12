// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import { readFile } from "node:fs/promises";
import { ESLint } from "eslint";
import { Window } from "happy-dom";
import { typescriptLanguageOptions } from "../eslint.config.mjs";

const visibleAttributes = new Set([
  "alt",
  "aria-description",
  "aria-label",
  "aria-roledescription",
  "aria-valuetext",
  "description",
  "helperText",
  "label",
  "placeholder",
  "title",
  "valueText",
]);

function containsLiteral(node) {
  switch (node?.type) {
    case "Literal":
      return typeof node.value === "string" && node.value.trim().length > 0;
    case "TemplateLiteral":
      return node.quasis.some(({ value }) => value.cooked?.trim());
    case "ConditionalExpression":
      return (
        containsLiteral(node.consequent) || containsLiteral(node.alternate)
      );
    case "LogicalExpression":
      return (
        containsLiteral(node.right) ||
        (node.operator !== "&&" && containsLiteral(node.left))
      );
    case "BinaryExpression":
      return (
        node.operator === "+" &&
        (containsLiteral(node.left) || containsLiteral(node.right))
      );
    case "TSAsExpression":
    case "TSSatisfiesExpression":
      return containsLiteral(node.expression);
    default:
      return false;
  }
}

const uiRule = {
  meta: { messages: { catalog: "Move this UI text into src/i18n.ts." } },
  create(context) {
    function report(node) {
      context.report({ node, messageId: "catalog" });
    }
    return {
      JSXText(node) {
        if (node.value.trim()) {
          report(node);
        }
      },
      JSXAttribute(node) {
        if (
          visibleAttributes.has(node.name.name) &&
          containsLiteral(node.value)
        ) {
          report(node);
        }
        if (node.name.name === "dangerouslySetInnerHTML") {
          context.report({
            node,
            message: "Use safe React rendering for UI content.",
          });
        }
      },
      JSXExpressionContainer(node) {
        const { parent } = node;
        const visible =
          parent.type !== "JSXAttribute" ||
          visibleAttributes.has(parent.name.name);
        if (visible && containsLiteral(node.expression)) {
          report(node);
        }
      },
    };
  },
};

const eslint = new ESLint({
  overrideConfigFile: true,
  overrideConfig: [
    { ignores: ["**/*.test.*", "**/*.spec.*"] },
    {
      files: ["src/**/*.{ts,tsx}"],
      languageOptions: typescriptLanguageOptions,
      plugins: { veriflow: { rules: { catalog: uiRule } } },
      rules: { "veriflow/catalog": "error" },
    },
  ],
});

const results = await eslint.lintFiles(["src/**/*.{ts,tsx}"]);
const output = (await eslint.loadFormatter("stylish")).format(results);
if (output) {
  process.stderr.write(output);
  process.exitCode = 1;
}

const window = new Window({ settings: { enableJavaScriptEvaluation: false } });
try {
  const html = await readFile(
    new URL("../index.html", import.meta.url),
    "utf8",
  );
  const doc = window.document;
  doc.write(html);
  doc.querySelectorAll("script, style").forEach((node) => node.remove());
  const htmlHasText =
    doc.title.trim() ||
    doc.body.textContent?.trim() ||
    [...doc.querySelectorAll("*")].some((element) =>
      [...visibleAttributes].some((attribute) =>
        element.getAttribute(attribute)?.trim(),
      ),
    );
  if (htmlHasText) {
    console.error("index.html contains embedded UI text. Use src/i18n.ts.");
    process.exitCode = 1;
  }
} finally {
  await window.happyDOM.close();
}
if (!process.exitCode) {
  console.log("UI text scan passed (JSX and HTML entry).");
}

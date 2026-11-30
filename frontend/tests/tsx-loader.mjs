import fs from "node:fs";
import module from "node:module";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import ts from "typescript";

const frontendRoot = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  ".."
);
const srcRoot = path.join(frontendRoot, "src");

const EXTENSIONS = [".tsx", ".ts", ".mts", ".mjs", ".js"];

function resolveFilePath(candidate) {
  if (fs.existsSync(candidate) && fs.statSync(candidate).isFile()) {
    return candidate;
  }
  for (const ext of EXTENSIONS) {
    const withExt = candidate + ext;
    if (fs.existsSync(withExt) && fs.statSync(withExt).isFile()) {
      return withExt;
    }
  }
  for (const ext of EXTENSIONS) {
    const indexFile = path.join(candidate, `index${ext}`);
    if (fs.existsSync(indexFile) && fs.statSync(indexFile).isFile()) {
      return indexFile;
    }
  }
  return null;
}

const NEXT_LINK_STUB_URL = pathToFileURL(
  path.join(frontendRoot, "tests", "__virtual_next_link_stub.mjs")
).href;

module.registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier === "next/link") {
      return {
        shortCircuit: true,
        url: NEXT_LINK_STUB_URL,
      };
    }

    if (specifier.startsWith("@/")) {
      const target = resolveFilePath(path.join(srcRoot, specifier.slice(2)));
      if (target) {
        return {
          shortCircuit: true,
          url: pathToFileURL(target).href,
        };
      }
    }

    if (
      (specifier.startsWith("./") || specifier.startsWith("../")) &&
      context.parentURL?.startsWith("file:")
    ) {
      const parentDir = path.dirname(fileURLToPath(context.parentURL));
      const target = resolveFilePath(path.resolve(parentDir, specifier));
      if (target) {
        return {
          shortCircuit: true,
          url: pathToFileURL(target).href,
        };
      }
    }

    return nextResolve(specifier, context);
  },

  load(url, context, nextLoad) {
    if (url === NEXT_LINK_STUB_URL) {
      return {
        format: "module",
        shortCircuit: true,
        source: `
          import { jsx } from "react/jsx-runtime";
          export default function NextLinkStub({ href, children, ...rest }) {
            const resolvedHref = typeof href === "string" ? href : String(href?.pathname ?? "");
            return jsx("a", { href: resolvedHref, ...rest, children });
          }
        `,
      };
    }

    if (url.startsWith("file:") && (url.endsWith(".ts") || url.endsWith(".tsx"))) {
      const filePath = fileURLToPath(url);
      const sourceText = fs.readFileSync(filePath, "utf8");
      const transpiled = ts.transpileModule(sourceText, {
        fileName: filePath,
        compilerOptions: {
          target: ts.ScriptTarget.ES2022,
          module: ts.ModuleKind.ESNext,
          jsx: ts.JsxEmit.ReactJSX,
          esModuleInterop: true,
          sourceMap: false,
        },
      });
      return {
        format: "module",
        shortCircuit: true,
        source: transpiled.outputText,
      };
    }

    return nextLoad(url, context);
  },
});

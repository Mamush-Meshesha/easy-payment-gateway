// Dev only: lets `node --watch -r ./ts-register.js src/app.ts` run TypeScript directly.
// Transpiles each .ts file on require with the service's own tsconfig (no type check:
// run tsc for that). Uses only the `typescript` package already in every Node image.
const fs = require('fs');
const path = require('path');
const ts = require(require.resolve('typescript', { paths: [process.cwd()] }));

const configPath = ts.findConfigFile(process.cwd(), ts.sys.fileExists);
if (!configPath) throw new Error(`No tsconfig.json found from ${process.cwd()}`);
const { config, error } = ts.readConfigFile(configPath, ts.sys.readFile);
if (error) throw new Error(ts.flattenDiagnosticMessageText(error.messageText, '\n'));
const { options } = ts.parseJsonConfigFileContent(config, ts.sys, path.dirname(configPath));
const compilerOptions = { ...options, module: ts.ModuleKind.CommonJS, sourceMap: false, inlineSourceMap: true, inlineSources: true };

require.extensions['.ts'] = (module, filename) => {
  const { outputText } = ts.transpileModule(fs.readFileSync(filename, 'utf8'), { compilerOptions, fileName: filename });
  module._compile(outputText, filename);
};

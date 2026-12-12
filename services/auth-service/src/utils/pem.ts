import fs from 'fs';

/** MTLS_* settings hold a file path or the PEM itself (ECS, from Secrets Manager). */
export function readPem(pathOrPem: string): Buffer {
  return pathOrPem.trimStart().startsWith('-----BEGIN ') ? Buffer.from(pathOrPem) : fs.readFileSync(pathOrPem);
}

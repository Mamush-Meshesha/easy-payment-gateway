#!/usr/bin/env node
// Fails when a package that ships has a known high or critical vulnerability.
//
//   node scripts/ci/npm-audit.mjs . frontend sdks/node
//
// An accepted advisory is listed in npm-audit-exceptions.json with the reason and
// a date. After that date it fails again, so nothing is accepted for ever.
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';

const exceptions = JSON.parse(readFileSync(new URL('npm-audit-exceptions.json', import.meta.url)));
const today = new Date().toISOString().slice(0, 10);
const used = new Set();
let failed = false;

for (const dir of process.argv.slice(2)) {
  const { stdout } = spawnSync('npm', ['audit', '--omit=dev', '--json'], { cwd: dir, encoding: 'utf8', maxBuffer: 64 << 20 });
  const report = JSON.parse(stdout || '{}');
  // No report is not a clean report.
  if (!report.vulnerabilities) {
    console.error(`${dir}: npm audit gave no report: ${report.message ?? report.error?.summary ?? 'no output'}`);
    failed = true;
    continue;
  }
  // "via" holds the advisories themselves; names in it point to other entries.
  const advisories = new Map();
  for (const v of Object.values(report.vulnerabilities))
    for (const a of v.via) if (typeof a === 'object' && ['high', 'critical'].includes(a.severity)) advisories.set(a.url, a);

  for (const a of advisories.values()) {
    const id = a.url.split('/').pop();
    const accepted = exceptions[id];
    if (accepted && accepted.until >= today) {
      used.add(id);
      console.log(`${dir}: accepted until ${accepted.until}: ${a.name} ${id} (${accepted.reason})`);
      continue;
    }
    failed = true;
    console.error(`${dir}: ${a.severity}: ${a.name} ${a.range}: ${a.title} ${a.url}${accepted ? ' (exception expired)' : ''}`);
  }
}
for (const id of Object.keys(exceptions)) if (!used.has(id)) console.log(`exception ${id} is no longer needed: remove it`);
process.exit(failed ? 1 : 0);

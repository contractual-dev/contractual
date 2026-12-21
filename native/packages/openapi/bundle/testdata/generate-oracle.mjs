// SPDX-License-Identifier: Apache-2.0
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';

const testdata = path.dirname(fileURLToPath(import.meta.url));
const packageDir = path.dirname(testdata);
const repository = path.resolve(packageDir, '../../../../');
const baseline = process.argv[2] && path.resolve(process.argv[2]);
if (!baseline) throw new Error('Pass the installed legacy baseline checkout directory');
const baselineCommit = execFileSync('git', ['-C', baseline, 'rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();
if (baselineCommit !== '9690dd2a5dd8680e692f1999afa134aae40756de') {
  throw new Error('Oracle regeneration requires the frozen 9690dd2 baseline checkout');
}
const requireGovernance = createRequire(path.join(baseline, 'packages/governance/package.json'));
const redocly = await import(requireGovernance.resolve('@redocly/openapi-core'));
const fixtures = path.join(repository, 'tests/fixtures/openapi');
const cases = Object.fromEntries(fs.readdirSync(fixtures).map(name => [`fixtures/${name}`, path.join(fixtures, name)]));
for (const name of ['absent', 'empty', 'null', 'other-nulls', 'null-response']) {
  cases[`shape/${name}.json`] = path.join(testdata, 'shape', `${name}.json`);
}
for (const name of ['external/api.yaml', 'external/missing.yaml', 'collision/api.json', 'refs/api.yaml']) {
  cases[name] = path.join(testdata, name);
}
const result = {};
for (const [name, file] of Object.entries(cases)) {
  try {
    const config = await redocly.loadConfig();
    const bundle = await redocly.bundle({ ref: file, config });
    result[name] = {
      sha256: createHash('sha256').update(JSON.stringify(bundle.bundle.parsed)).digest('hex'),
      problems: bundle.problems.map(problem => ({
        rule: problem.ruleId,
        severity: problem.severity,
        path: problem.location?.[0]?.pointer,
        message: problem.message.replaceAll(packageDir, '<package>'),
      })),
    };
  } catch (error) {
    result[name] = { thrown: error.message };
  }
}
fs.writeFileSync(path.join(testdata, 'oracle.json'), `${JSON.stringify(result, null, 2)}\n`);

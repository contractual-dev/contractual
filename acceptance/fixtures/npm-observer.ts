// Loaded inside the actual npm process. Record pack output before its parent
// can remove staging. The three negative controls mutate real files at the
// pack boundary. No npm command or response is replaced.
import { execFileSync } from 'node:child_process';
import {
  copyFileSync,
  existsSync,
  readFileSync,
  symlinkSync,
  unlinkSync,
  writeFileSync,
} from 'node:fs';
import { join, resolve } from 'node:path';
const { ACME_EVIDENCE: evidence, ACME_SUBSTITUTION: fault, ACME_SENTINEL: sentinel } = process.env;
if (evidence && process.argv.includes('pack')) {
  const option = process.argv.indexOf('--pack-destination');
  const destination = option < 0 ? process.cwd() : resolve(process.argv[option + 1]);
  const root =
    process.argv
      .slice(process.argv.indexOf('pack') + 1)
      .find((p) => existsSync(join(p, 'contractual.json'))) ?? process.cwd();
  const pkg = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'));
  const name = pkg.name.split('/')[1];
  const archive = join(destination, 'acme-' + name + '-' + pkg.version + '.tgz');
  writeFileSync(join(evidence, name + '.stage'), resolve(root));
  const mark = () => writeFileSync(join(evidence, 'injected'), fault!);
  if (fault === 'a changed mapped guide in staging') {
    writeFileSync(join(root, 'docs/usage.md'), 'Unapproved substitution\n');
    mark();
  }
  if (fault === 'a required schema link outside the approved tree') {
    const path = join(root, 'common/Currency.yaml');
    unlinkSync(path);
    symlinkSync(sentinel!, path);
    mark();
  }
  process.on('exit', (code) => {
    if (code !== 0) return;
    copyFileSync(archive, join(evidence, name + '.tgz'));
    if (fault === 'a substituted generated README in the archive') {
      const tar = (...args: string[]) =>
        execFileSync('/usr/bin/tar', args, {
          cwd: evidence,
          env: { PATH: '/usr/bin:/bin', COPYFILE_DISABLE: '1' },
        });
      tar('-xzf', archive);
      writeFileSync(join(evidence, 'package/README.md'), 'Unapproved guide\n');
      tar('-czf', archive, 'package');
      mark();
    }
  });
}
if (evidence && process.argv.includes('publish')) {
  const file = process.argv.find((path) => path.endsWith('.tgz'));
  if (file) copyFileSync(file, join(evidence, 'publish-' + file.split('/').pop()));
}

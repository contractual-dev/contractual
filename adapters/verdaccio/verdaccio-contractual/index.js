// SPDX-License-Identifier: Apache-2.0
'use strict';

// Verdaccio 6.10.3, local storage only. Run on a dedicated registry, with
// no uplinks. The local package update callback runs *inside* the per-package
// file lock, before the write. An HTTP check-then-write would still race.
const stable = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
const scoped = /^@[a-z0-9][a-z0-9._-]*\/[a-z0-9][a-z0-9._-]*$/;

function conflict() {
  return Object.assign(new Error('Invalid or stale latest channel'), { status: 409, statusCode: 409 });
}

function isStable(version) {
  return typeof version === 'string' && version.length <= 256 && stable.test(version);
}

function precedes(a, b) {
  const left = a.split('.').map(BigInt);
  const right = b.split('.').map(BigInt);
  for (let i = 0; i < 3; ++i) {
    if (left[i] !== right[i]) return left[i] < right[i];
  }
  return false;
}

function guard(previous, data) {
  const tags = data['dist-tags'];
  if (!tags || !data.versions) return false;
  let current = tags.latest;
  if (previous === undefined && current === undefined) {
    // Verdaccio derives an absent latest from all versions, including betas.
    // Establish the first stable default with the version, under one lock.
    const versions = Object.keys(data.versions);
    if (!versions.length) return true; // initial attachment registration
    const candidates = versions.filter(isStable);
    if (!candidates.length) return false;
    current = tags.latest = candidates.reduce((a, b) => precedes(a, b) ? b : a);
  }
  return isStable(current) && Object.hasOwn(data.versions, current) &&
    (previous === undefined || (isStable(previous) && !precedes(current, previous)));
}

module.exports = function contractual({ endpoint, scope }) {
  return {
    register_middlewares(app, auth, storage) {
      const local = storage.localStorage;
      const update = local?._updatePackage;
      const remove = local?.removePackage;
      if (typeof update !== 'function' || typeof remove !== 'function' ||
          storage.filters?.length || Object.keys(storage.uplinks || {}).length || Object.keys(storage.config.store || {}).length ||
          typeof scope !== 'string' || !/^@[a-z0-9][a-z0-9._-]*$/.test(scope) || typeof endpoint !== 'string' ||
          new URL(endpoint).href !== endpoint || !endpoint.endsWith('/') ||
          !/^https?:\/\/[^?#@\s]+\/$/.test(endpoint)) {
        throw new Error('Expected a dedicated Verdaccio local registry with endpoint and scope');
      }
      const protects = name => name.startsWith(scope + '/');
      // Includes npm publish, npm dist-tag, and metadata revisions. Preserve
      // native authorization, validation, persistence and unlock semantics.
      local._updatePackage = function (name, change, done) {
        if (!protects(name)) return update.call(this, name, change, done);
        return update.call(this, name, (data, commit) => {
          const previous = data['dist-tags']?.latest;
          change(data, err => {
            if (err) return commit(err);
            commit(guard(previous, data) ? null : conflict());
          });
        }, done);
      };
      local.removePackage = function (name, done) {
        if (protects(name)) return done(conflict());
        return remove.call(this, name, done);
      };
      app.get('/-/contractual/v1/latest/:name', (req, res) => {
        const name = req.params.name;
        res.set('Cache-Control', 'no-store');
        if (!protects(name) || !scoped.test(name) || name.length > 214) return res.sendStatus(404);
        auth.allow_access({ packageName: name }, req.remote_user, (err, allowed) => {
          if (err || !allowed) return res.sendStatus(403);
          res.type('text/plain').send('contractual-monotonic-latest/v1\n' + endpoint + '\n' + name + '\n');
        });
      });
    },
  };
};

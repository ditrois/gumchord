import test from 'node:test';
import assert from 'node:assert/strict';
import { REPOSITORIES, verifiedRepository } from './repository-identity.mjs';

const metadata = (role, name) => ({ id: REPOSITORIES[role].id, private: REPOSITORIES[role].private,
  owner: { login: 'ditrois' }, name, full_name: `ditrois/${name}`, archived: false });

for (const [role, policy] of Object.entries(REPOSITORIES)) {
  for (const name of policy.names) {
    test(`accepts the ${role} repository's verified ${name} identity`, () => {
      assert.equal(verifiedRepository(role, metadata(role, name)), `ditrois/${name}`);
    });
  }
}

test('the reused public gumchord name never authorizes private issue operations', () => {
  assert.throws(() => verifiedRepository('issues', metadata('code', 'gumchord')));
  assert.throws(() => verifiedRepository('code', metadata('issues', 'gumchord')));
});

for (const [label, change] of [
  ['wrong ID', { id: 1 }], ['string ID', { id: '1485844407' }], ['public visibility', { private: false }],
  ['missing visibility', { private: undefined }], ['another owner', { owner: { login: 'other' } }],
  ['inconsistent full name', { full_name: 'ditrois/gumchord-code' }],
  ['unapproved name', { name: 'another', full_name: 'ditrois/another' }], ['archived repository', { archived: true }],
  ['incomplete archive status', { archived: undefined }],
]) {
  test(`rejects ${label} without falling back to the old name`, () => {
    assert.throws(() => verifiedRepository('issues', { ...metadata('issues', 'gumchord-private'), ...change }));
  });
}

test('unknown roles and missing metadata cannot authorize operations', () => {
  assert.throws(() => verifiedRepository('other', metadata('code', 'gumchord-code')));
  assert.throws(() => verifiedRepository('issues', null));
  assert.ok(Object.isFrozen(REPOSITORIES) && Object.isFrozen(REPOSITORIES.issues.names));
});

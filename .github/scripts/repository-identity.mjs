// Repository metadata only. Never resolves credentials, calls an API or writes.
export const REPOSITORIES = Object.freeze({
  code: Object.freeze({ id: 1489463633, private: false, names: Object.freeze(['gumchord-code', 'gumchord']) }),
  issues: Object.freeze({ id: 1485844407, private: true, names: Object.freeze(['gumchord', 'gumchord-private']) }),
});

/** A reused name is not authority: ID, owner and visibility must all match. */
export function verifiedRepository(role, metadata) {
  const expected = REPOSITORIES[role];
  if (!expected || !metadata || metadata.id !== expected.id || metadata.private !== expected.private
      || metadata.owner?.login !== 'ditrois' || !expected.names.includes(metadata.name)
      || metadata.full_name !== `ditrois/${metadata.name}` || metadata.archived !== false) {
    throw Error('Repository identity or visibility mismatch; no operation authorized');
  }
  return metadata.full_name;
}

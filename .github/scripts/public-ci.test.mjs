import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync, readdirSync} from 'node:fs';
const source = readFileSync(new URL('../workflows/ci.yml', import.meta.url), 'utf8');
test('public CI uses hosted runners, read-only permissions and no operational writers', () => {
  assert.deepEqual(readdirSync(new URL('../workflows/', import.meta.url)), ['ci.yml']);
  assert.match(source, /runs-on: ubuntu-latest/);
  assert.match(source, /permissions:\n  contents: read/);
  assert.match(source, /persist-credentials: false/);
  assert.doesNotMatch(source, /self-hosted|ditrois-ci-ovh|secrets\.|pull_request_target|schedule:|workflow_dispatch:|environment:|ssh |wrangler|gh issue|issues: write/);
  for (const command of ['go test -race ./...', 'go vet ./...', 'npm test', 'test_seo_checks.py', 'go mod verify', 'govulncheck -scan=module', 'npm audit', 'CGO_ENABLED=0 go build']) {
    assert.ok(source.includes(command), command);
  }
  for (const match of source.matchAll(/uses: (\S+)@([^\s]+)/g)) assert.match(match[2], /^[a-f0-9]{40}$/);
});

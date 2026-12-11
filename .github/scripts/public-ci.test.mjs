import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync, readdirSync} from 'node:fs';
const source = readFileSync(new URL('../workflows/ci.yml', import.meta.url), 'utf8');
test('public CI uses hosted runners, read-only permissions and no operational writers', () => {
  assert.deepEqual(readdirSync(new URL('../workflows/', import.meta.url)).sort(), ['ci.yml', 'deployment-preparation.yml']);
  assert.match(source, /runs-on: ubuntu-latest/);
  assert.match(source, /permissions:\n  contents: read/);
  assert.match(source, /persist-credentials: false/);
  assert.doesNotMatch(source, /self-hosted|ditrois-ci-ovh|secrets\.|pull_request_target|schedule:|workflow_dispatch:|environment:|ssh |wrangler|gh issue|issues: write/);
  for (const command of ['go test -race ./...', 'go vet ./...', 'npm test', 'test_seo_checks.py', 'go mod verify', 'govulncheck -scan=module', 'npm audit', 'CGO_ENABLED=0 go build']) {
    assert.ok(source.includes(command), command);
  }
  for (const match of source.matchAll(/uses: (\S+)@([^\s]+)/g)) assert.match(match[2], /^[a-f0-9]{40}$/);
  assert.ok(source.includes('repository-identity.test.mjs'));
  assert.ok(source.includes('test_build_release.py'));
});

test('the preparation workflow cannot execute or reach deployment infrastructure', () => {
  const preparation = readFileSync(new URL('../workflows/deployment-preparation.yml', import.meta.url), 'utf8');
  const executable = preparation.split('\n').filter(line => !line.trimStart().startsWith('#')).join('\n');
  assert.match(executable, /on:\n  workflow_dispatch:\n/);
  assert.match(executable, /permissions:\n  contents: read/);
  assert.match(executable, /if: \$\{\{ false && github\.repository_id == '1489463633' \}\}/);
  assert.match(executable, /runs-on: ubuntu-latest/);
  assert.match(executable, /timeout-minutes: 1/);
  assert.deepEqual([...executable.matchAll(/^\s+run: (.+)$/gm)].map(match => match[1]), ['exit 1']);
  assert.doesNotMatch(executable, /uses:|secrets\.|env:|environment:|workflow_run:|push:|pull_request|schedule:|ssh|curl|fetch|wrangler|gh |write|self-hosted|ditrois-deploy/);
});

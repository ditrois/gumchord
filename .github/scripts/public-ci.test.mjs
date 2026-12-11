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
  assert.ok(source.includes('test_release_control.py'));
});

test('inactive release implementation retains independent job, step and CLI locks', () => {
  const preparation = readFileSync(new URL('../workflows/deployment-preparation.yml', import.meta.url), 'utf8');
  const executable = preparation.split('\n').filter(line => !line.trimStart().startsWith('#')).join('\n');
  assert.match(executable, /on:\n  workflow_dispatch:\n    inputs:\n      ci_run_id:/);
  assert.match(executable, /permissions:\n  contents: read/);
  assert.match(executable, /actions: read/);
  assert.match(executable, /if: \$\{\{ false && github\.repository_id == '1489463633' && github\.event_name == 'workflow_dispatch' && github\.ref == 'refs\/heads\/main' && github\.event\.repository\.private == false \}\}/);
  assert.match(executable, /runs-on: ubuntu-latest/);
  assert.match(executable, /cancel-in-progress: false/);
  assert.match(executable, /steps:\n      - name: Refuse deployment even if the job guard is removed\n        run: exit 1\n      - name: Checkout/);
  const helper = readFileSync(new URL('release-control.py', import.meta.url), 'utf8');
  assert.match(helper, /^PREPARATION_ONLY = True$/m);
  assert.match(helper, /def main\([^\n]*\):\n    require\(not PREPARATION_ONLY,/);
  assert.doesNotMatch(executable, /workflow_run:|push:|pull_request|schedule:|issues:|write|self-hosted|ditrois-deploy|download-artifact|upload-artifact/);
  assert.match(executable, /persist-credentials: false/);
  assert.match(executable, /cache: false/);
  assert.equal((executable.match(/secrets\./g) ?? []).length, 1);
  assert.match(executable, /name: Recheck exact CI and main then use existing scoped receiver once\n        env:\n          GH_TOKEN: \$\{\{ github.token \}\}\n          OVH_DEPLOY_HOST: \$\{\{ vars.OVH_DEPLOY_HOST \}\}\n          OVH_DEPLOY_KNOWN_HOSTS: \$\{\{ vars.OVH_DEPLOY_KNOWN_HOSTS \}\}\n          OVH_DEPLOY_SSH_KEY: \$\{\{ secrets.OVH_DEPLOY_SSH_KEY \}\}/);
  assert.match(executable, /go-version: '1.27.5'/);
  for (const match of executable.matchAll(/uses: (\S+)@([^\s]+)/g)) assert.match(match[2], /^[a-f0-9]{40}$/);
  assert.match(executable, /run: python3 \.github\/scripts\/release-control\.py deploy/);
});

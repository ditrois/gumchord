import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync, readdirSync} from 'node:fs';
import vm from 'node:vm';
const source = readFileSync(new URL('../workflows/ci.yml', import.meta.url), 'utf8');
test('public CI uses hosted runners, read-only permissions and no operational writers', () => {
  assert.deepEqual(readdirSync(new URL('../workflows/', import.meta.url)).sort(), ['auto-deploy.yml', 'ci.yml', 'deployment-preparation.yml', 'ssh-status.yml']);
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
  assert.ok(source.includes('test_ssh_status.py'));
  assert.ok(source.includes('test_auto_release.py'));
});

test('automatic releases are eligible only for the exact successful main CI', () => {
  const workflow = readFileSync(new URL('../workflows/auto-deploy.yml', import.meta.url), 'utf8');
  assert.match(workflow, /on:\n  workflow_run:\n    workflows: \[CI\]\n    branches: \[main\]\n    types: \[completed\]/);
  assert.match(workflow, /group: gumchord-production-release\n  cancel-in-progress: false/);
  assert.match(workflow, /runs-on: ubuntu-latest/);
  assert.match(workflow, /environment:\n      name: gumchord-auto-production/);
  assert.doesNotMatch(workflow, /workflow_dispatch|pull_request|workflow_call|schedule:|self-hosted|download-artifact|contents: write|actions: write/);
  assert.equal((workflow.match(/\bwrite\b/g) ?? []).length, 1);
  assert.match(workflow, /id-token: write/);
  assert.match(workflow, /persist-credentials: false/);
  assert.match(workflow, /-ldflags "-X app\/support\/releaseinfo\.Commit=\$CANDIDATE"/);
  const [, pre, end] = workflow.split(/(      - name: Submit once or verify only through signed, restricted SSH)/);
  assert.ok(pre && end);
  assert.doesNotMatch(pre, /secrets\./);
  assert.equal((workflow.match(/secrets\./g) ?? []).length, 1);
  for (const match of workflow.matchAll(/uses: (\S+)@([^\s]+)/g)) assert.match(match[2], /^[a-f0-9]{40}$/);
  const condition = workflow.match(/    if: >-\n([\s\S]+?)\n    runs-on:/)[1].trim();
  const github = {repository_id:'1489463633', ref:'refs/heads/main', sha:'example', run_attempt:'1', event:{
    repository:{private:false}, workflow_run:{workflow_id:446513658, event:'push', status:'completed',
      conclusion:'success', head_branch:'main', head_repository:{id:1489463633}, head_sha:'example'}}};
  const verify = (g, mode) => vm.runInNewContext(condition, {github:g, vars:{GUMCHORD_AUTO_DEPLOY_MODE:mode}});
  assert.equal(verify(github, 'check'), true);
  assert.equal(verify(github, 'deploy'), true);
  assert.equal(verify(github, ''), false);
  for (const change of [g=>{g.ref='refs/heads/feature';},g=>{g.sha='old';},g=>{g.run_attempt='2';},
    g=>{g.event.workflow_run.conclusion='failure';},g=>{g.event.workflow_run.event='pull_request';},
    g=>{g.event.workflow_run.workflow_id=2;},g=>{g.event.workflow_run.head_repository.id=2;},
    g=>{g.event.repository.private=true;},g=>{g.repository_id='2';}]) {
    const unsafe=structuredClone(github);change(unsafe);assert.equal(verify(unsafe,'deploy'),false);
  }
});

test('SSH status workflow is manual main-only owner-approved and separate from deployment', () => {
  const status = readFileSync(new URL('../workflows/ssh-status.yml', import.meta.url), 'utf8');
  const executable = status.split('\n').filter(line => !line.trimStart().startsWith('#')).join('\n');
  assert.match(executable, /on:\n  workflow_dispatch:\n    inputs:\n      receipt_commit:/);
  assert.match(executable, /permissions:\n  contents: read/);
  assert.match(executable, /environment:\n      name: gumchord-production/);
  assert.match(executable, /runs-on: ubuntu-latest/);
  assert.match(executable, /timeout-minutes: 5/);
  assert.match(executable, /persist-credentials: false/);
  assert.match(executable, /ref: \$\{\{ github.sha \}\}/);
  assert.equal((executable.match(/secrets\./g) ?? []).length, 1);
  assert.deepEqual([...executable.matchAll(/^\s+run: (.+)$/gm)].map(match => match[1]), ['python3 .github/scripts/ssh-status.py']);
  assert.doesNotMatch(executable, /push:|pull_request|schedule:|workflow_run:|workflow_call:|write|release-control|build-release|upload-artifact|download-artifact|setup-go|setup-node|self-hosted|continue-on-error/);
  for (const match of executable.matchAll(/uses: (\S+)@([^\s]+)/g)) assert.match(match[2], /^[a-f0-9]{40}$/);
  const condition = executable.match(/^    if: \$\{\{ (.+) \}\}$/m)?.[1];
  const good = {repository_id:'1489463633',event_name:'workflow_dispatch',ref:'refs/heads/main',actor_id:'73281575',actor:'nyomanjyotisa',event:{repository:{private:false}}};
  assert.equal(vm.runInNewContext(condition,{github:good}),true);
  for (const change of [g=>{g.repository_id='1485844407';},g=>{g.event_name='pull_request';},g=>{g.ref='refs/heads/feature';},g=>{g.actor_id='1';},g=>{g.actor='other';},g=>{g.event.repository.private=true;}]) {
    const github=structuredClone(good);change(github);
    assert.equal(vm.runInNewContext(condition,{github}),false);
  }
  const helper=readFileSync(new URL('ssh-status.py',import.meta.url),'utf8');
  assert.match(helper, /"status " \+ target/);
  assert.match(helper, /current_live_release_verified": False/);
  assert.doesNotMatch(helper, /ssh-keyscan|release-control|build-release|systemctl|scp |rsync |sftp|shell=True/);
});

test('activation candidate is manual owner/main-only with explicit cutover, schema and writer approval', () => {
  const preparation = readFileSync(new URL('../workflows/deployment-preparation.yml', import.meta.url), 'utf8');
  const executable = preparation.split('\n').filter(line => !line.trimStart().startsWith('#')).join('\n');
  assert.match(executable, /on:\n  workflow_dispatch:\n    inputs:\n      ci_run_id:/);
  assert.match(executable, /permissions:\n  contents: read/);
  assert.match(executable, /actions: read/);
  const condition = executable.match(/^    if: \$\{\{ (.+) \}\}$/m)?.[1];
  assert.ok(condition);
  const good = {repository_id:'1489463633',event_name:'workflow_dispatch',ref:'refs/heads/main',actor_id:'73281575',actor:'nyomanjyotisa',event:{repository:{private:false}}};
  const confirmed = {build_only:false,confirm_application_cutover:true,confirm_schema_upgrade:true,confirm_writer_coordination:true};
  const reviewOnly = {build_only:true,confirm_application_cutover:false,confirm_schema_upgrade:false,confirm_writer_coordination:false};
  assert.equal(vm.runInNewContext(condition,{github:good,inputs:confirmed}),true);
  assert.equal(vm.runInNewContext(condition,{github:good,inputs:reviewOnly}),true);
  assert.match(executable,/build_only:\n\s+description: [^\n]+\n\s+type: boolean\n\s+required: true\n\s+default: true/);
  for(const name of Object.keys(confirmed).filter(name => name !== 'build_only')){
    assert.equal(vm.runInNewContext(condition,{github:good,inputs:{...confirmed,[name]:false}}),false);
    assert.equal(vm.runInNewContext(condition,{github:good,inputs:{...reviewOnly,[name]:true}}),false);
    assert.match(executable,new RegExp(name+':\\n\\s+description: [^\\n]+\\n\\s+type: boolean\\n\\s+required: true\\n\\s+default: false'));
  }
  for(const change of [g=>{g.repository_id='1485844407';},g=>{g.event_name='push';},g=>{g.event_name='pull_request';},g=>{g.ref='refs/heads/feature';},g=>{g.actor_id='1';},g=>{g.actor='other';},g=>{g.event.repository.private=true;}]){
    const github=structuredClone(good);change(github);
    assert.equal(vm.runInNewContext(condition,{github,inputs:confirmed}),false);
    assert.equal(vm.runInNewContext(condition,{github,inputs:reviewOnly}),false);
  }
  assert.match(executable, /runs-on: ubuntu-latest/);
  assert.match(executable, /cancel-in-progress: false/);
  assert.match(executable, /environment:\n      name: gumchord-production/);
  assert.match(executable, /steps:\n      - name: Checkout exact workflow main commit without persisted credentials/);
  const helper = readFileSync(new URL('release-control.py', import.meta.url), 'utf8');
  assert.match(helper, /def validate_invocation\(candidate, context\):/);
  for(const name of ['CONFIRM_APPLICATION_CUTOVER','CONFIRM_SCHEMA_UPGRADE','CONFIRM_WRITER_COORDINATION'])assert.ok(helper.includes('"'+name+'"'));
  assert.match(helper, /GITHUB_TRIGGERING_ACTOR"\) == "nyomanjyotisa"/);
  const main = helper.slice(helper.indexOf('def main('));
  assert.ok(main.indexOf('validate_invocation(candidate, context)') < main.indexOf('client = GitHub()'));
  assert.match(helper,/RECEIVER_GUARD = "gumchord-activation-publication-v1"/);
  assert.match(helper,/receipt.get\("receiver_guard"\) == RECEIVER_GUARD/);
  assert.doesNotMatch(executable, /workflow_run:|push:|pull_request|schedule:|workflow_call:|issues:|\bwrite\b|self-hosted|ditrois-deploy|continue-on-error/);
  assert.match(executable, /persist-credentials: false/);
  assert.match(executable, /cache: false/);
  assert.equal((executable.match(/secrets\./g) ?? []).length, 1);
  assert.match(executable, /name: Recheck exact CI and main then use existing scoped receiver once\n        env:\n          GH_TOKEN: \$\{\{ github.token \}\}\n          OVH_DEPLOY_HOST: \$\{\{ vars.OVH_DEPLOY_HOST \}\}\n          OVH_DEPLOY_KNOWN_HOSTS: \$\{\{ vars.OVH_DEPLOY_KNOWN_HOSTS \}\}\n          OVH_DEPLOY_SSH_KEY: \$\{\{ secrets.OVH_DEPLOY_SSH_KEY \}\}/);
  assert.match(executable, /go-version: '1.27.5'/);
  assert.match(executable, /-ldflags "-X app\/support\/releaseinfo\.Commit=\$CANDIDATE_SHA"/);
  for (const match of executable.matchAll(/uses: (\S+)@([^\s]+)/g)) assert.match(match[2], /^[a-f0-9]{40}$/);
  assert.match(executable, /run: python3 \.github\/scripts\/release-control\.py deploy/);
});

test('only the approved job can send the same package from this run and attempt', () => {
  const workflow = readFileSync(new URL('../workflows/deployment-preparation.yml', import.meta.url), 'utf8');
  const [, build, deploy] = workflow.split(/^  (?:package|deploy):\s*$/m);
  assert.ok(build && deploy);
  assert.doesNotMatch(build, /environment:|secrets\.|OVH_DEPLOY_|release-control\.py deploy|download-artifact/);
  assert.match(build, /sha256sum "\$RUNNER_TEMP\/gumchord-release\.tgz"/);
  assert.match(build, /path: \$\{\{ runner.temp \}\}\/gumchord-release.tgz/);
  assert.match(build, /overwrite: false/);
  assert.match(build, /artifact_id: \$\{\{ steps.artifact.outputs.artifact-id \}\}/);
  assert.match(build, /package_sha256: \$\{\{ steps.build.outputs.package_sha256 \}\}/);
  assert.match(build, /Package SHA-256: %s/);
  assert.match(build, />> "\$GITHUB_STEP_SUMMARY"/);
  assert.match(deploy, /needs: package/);
  const condition = deploy.match(/^    if: \$\{\{ (.+) \}\}$/m)?.[1];
  assert.ok(condition);
  const github = {run_id:'10', run_attempt:'2'};
  const inputs = {build_only:false,confirm_application_cutover:true,confirm_schema_upgrade:true,confirm_writer_coordination:true};
  for (const [result, build_run, build_attempt, expected] of [
    ['success','10','2',true], ['failure','10','2',false], ['skipped','10','2',false],
    ['success','9','2',false], ['success','10','1',false], ['success','','',false],
  ]) {
    assert.equal(vm.runInNewContext(condition,{github,inputs,needs:{package:{result,outputs:{build_run,build_attempt}}}}),expected);
  }
  const needs = {package:{result:'success',outputs:{build_run:'10',build_attempt:'2'}}};
  assert.equal(vm.runInNewContext(condition,{github,needs,inputs:{...inputs,build_only:true}}),false);
  assert.equal(vm.runInNewContext(condition,{github,needs,inputs:{...inputs,build_only:undefined}}),false);
  for(const key of Object.keys(inputs).filter(key => key !== 'build_only'))
    assert.equal(vm.runInNewContext(condition,{github,needs,inputs:{...inputs,[key]:false}}),false);
  assert.match(deploy, /environment:\n      name: gumchord-production\n      url: \$\{\{ needs.package.outputs.artifact_url \}\}/);
  assert.match(deploy, /PACKAGE_SHA256: \$\{\{ needs.package.outputs.package_sha256 \}\}/);
  assert.match(deploy, /artifact-ids: \$\{\{ needs.package.outputs.artifact_id \}\}/);
  assert.match(deploy, /digest-mismatch: error/);
  assert.doesNotMatch(deploy, /run-id:|github-token:|repository:|overwrite:|build-release\.py|go build|upload-artifact/);
  const sequence = ['release-control.py verify-transfer', 'uses: actions/download-artifact@',
    'release-control.py verify-package', 'secrets.OVH_DEPLOY_SSH_KEY', 'release-control.py deploy'];
  const indices = sequence.map(key => deploy.indexOf(key));
  assert.ok(indices.every((index, i) => index >= 0 && (i === 0 || index > indices[i - 1])));
  assert.equal(deploy.match(/\$RUNNER_TEMP\/gumchord-approved\/gumchord-release.tgz/g)?.length, 2);
});

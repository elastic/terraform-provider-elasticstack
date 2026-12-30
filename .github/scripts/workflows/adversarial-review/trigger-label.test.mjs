import assert from 'node:assert/strict';
import test from 'node:test';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { TRIGGER_LABEL, verifyTriggerLabel } = require('./lib/verify-label.js');
const verifyLabel = require('./verify-label.js');
const removeTriggerLabel = require('./remove-trigger-label.js');
const originalLib = require('../lib/verify-label.js');

function makeCore() {
  const outputs = {};
  return { outputs, setOutput: (k, v) => { outputs[k] = v; }, info() {} };
}

test('trigger label is adversarial-review and the original verify-openspec lib is untouched', () => {
  assert.equal(TRIGGER_LABEL, 'adversarial-review');
  assert.equal(originalLib.TRIGGER_LABEL, 'verify-openspec');
});

test('verifyTriggerLabel accepts only the exact adversarial-review label', () => {
  assert.equal(verifyTriggerLabel('adversarial-review').label_verified, true);
  for (const other of ['verify-openspec', 'Adversarial-Review', 'adversarial-review ', '', undefined]) {
    assert.equal(verifyTriggerLabel(other).label_verified, false, String(other));
  }
});

test('verify-label wrapper sets outputs from the event label', async () => {
  const ok = makeCore();
  await verifyLabel({ github: {}, context: { payload: { label: { name: 'adversarial-review' } } }, core: ok });
  assert.equal(ok.outputs.label_verified, 'true');

  const bad = makeCore();
  await verifyLabel({ github: {}, context: { payload: { label: { name: 'verify-openspec' } } }, core: bad });
  assert.equal(bad.outputs.label_verified, 'false');
  assert.match(bad.outputs.label_verified_reason, /expected: adversarial-review/);
});

test('remove-trigger-label removes adversarial-review from the pull request', async () => {
  const calls = [];
  const github = { rest: { issues: { removeLabel: async (a) => { calls.push(a); } } } };
  const core = makeCore();
  core.info = () => {};
  await removeTriggerLabel({
    github,
    context: { repo: { owner: 'acme', repo: 'demo' }, payload: { pull_request: { number: 7 } } },
    core,
  });
  assert.deepEqual(calls, [{ owner: 'acme', repo: 'demo', issue_number: 7, name: 'adversarial-review' }]);
  assert.equal(core.outputs.trigger_label_removed, 'true');
});

test('remove-trigger-label reports failure without throwing on non-404 errors', async () => {
  const github = { rest: { issues: { removeLabel: async () => { throw Object.assign(new Error('boom'), { status: 500 }); } } } };
  const core = makeCore();
  core.info = () => {};
  await removeTriggerLabel({
    github,
    context: { repo: { owner: 'a', repo: 'b' }, payload: { pull_request: { number: 1 } } },
    core,
  });
  assert.equal(core.outputs.trigger_label_removed, 'false');
});

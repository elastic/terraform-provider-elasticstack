const fs = require('fs');
const path = require('path');

const DEFAULT_OUT_DIR = '/tmp/gh-aw/agent/pr-context';

// HashiCorp agent skills (MPL-2.0): https://github.com/hashicorp/agent-skills
// Pinned to a commit SHA, never a branch, so upstream changes reach the agent only through a
// reviewed change to this constant (see dev-docs/high-level/code-review.md for how to bump it).
const SKILLS_OWNER = 'hashicorp';
const SKILLS_REPO = 'agent-skills';
const SKILLS_REF = '5e30fa5c867ba6777c37e4206babfd08049c396f';

const SKILLS = Object.freeze([
  { name: 'provider-resources', path: 'plugins/terraform/skills/provider-resources/SKILL.md' },
  { name: 'provider-test-patterns', path: 'plugins/terraform/skills/provider-test-patterns/SKILL.md' },
]);

const MAX_BYTES = 200 * 1024;

function appendIfExists(file, text) {
  if (fs.existsSync(file)) fs.appendFileSync(file, text);
}

/**
 * Fetches the pinned HashiCorp skills into <outDir>/hashicorp-skills/<name>.md. Never throws:
 * a failure is recorded in pr.md and EMIT.md so the agent reports partial coverage. Runs after
 * write-pr-context.js, which recreates the directory. The content is untrusted external data.
 */
module.exports = async function ({ github, core, outDir }) {
  const dir = outDir || DEFAULT_OUT_DIR;
  if (!fs.existsSync(dir)) {
    core.warning('No pr-context directory; skipping the HashiCorp skills fetch.');
    return;
  }
  const skillsDir = path.join(dir, 'hashicorp-skills');
  fs.rmSync(skillsDir, { recursive: true, force: true });

  const fetched = [];
  const unavailable = [];
  for (const skill of SKILLS) {
    try {
      const { data } = await github.rest.repos.getContent({
        owner: SKILLS_OWNER,
        repo: SKILLS_REPO,
        path: skill.path,
        ref: SKILLS_REF,
      });
      if (Array.isArray(data) || data?.type !== 'file' || data.encoding !== 'base64') {
        throw new Error('not a regular file');
      }
      const buf = Buffer.from(data.content ?? '', 'base64');
      if (buf.length === 0 || buf.length > MAX_BYTES) throw new Error(`unexpected size (${buf.length} bytes)`);
      fs.mkdirSync(skillsDir, { recursive: true });
      fs.writeFileSync(path.join(skillsDir, `${skill.name}.md`), buf);
      fetched.push(skill.name);
    } catch (error) {
      unavailable.push(skill.name);
      core.warning(`Could not fetch HashiCorp skill ${skill.name} at ${SKILLS_REF}: ${error.message}`);
    }
  }

  if (unavailable.length === 0) {
    appendIfExists(
      path.join(dir, 'pr.md'),
      `\nHashiCorp skills: available in hashicorp-skills/ (${fetched.join(', ')}), pinned at ${SKILLS_REF}.\n`
    );
    return;
  }
  const note =
    `HashiCorp skills unavailable: ${unavailable.join(', ')}. Report partial coverage: ` +
    'the Terraform provider and test checks ran without that reference.';
  appendIfExists(path.join(dir, 'pr.md'), `\n${note}\n`);
  appendIfExists(path.join(dir, 'EMIT.md'), `\n## HashiCorp skills\n\n${note}\n`);
};

module.exports.SKILLS_OWNER = SKILLS_OWNER;
module.exports.SKILLS_REPO = SKILLS_REPO;
module.exports.SKILLS_REF = SKILLS_REF;
module.exports.SKILLS = SKILLS;

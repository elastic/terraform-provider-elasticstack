import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { createRequire } from "node:module";

const fetchSkills = createRequire(import.meta.url)("./fetch-hashicorp-skills.js");
const { SKILLS_REF, SKILLS, SKILLS_OWNER, SKILLS_REPO } = fetchSkills;

function makeDir({ withPr = true } = {}) {
	const dir = fs.mkdtempSync(path.join(os.tmpdir(), "hc-skills-"));
	if (withPr) {
		fs.writeFileSync(path.join(dir, "pr.md"), "# PR #1\n\n## Context coverage\n\nComplete: this step omitted no files.\n");
		fs.writeFileSync(path.join(dir, "EMIT.md"), "# emit\n");
	}
	return dir;
}

function fakeGithub(handler) {
	const calls = [];
	return {
		calls,
		github: {
			rest: {
				repos: {
					getContent: async (params) => {
						calls.push(params);
						return handler(params);
					},
				},
			},
		},
	};
}

const file = (text) => ({ data: { type: "file", encoding: "base64", content: Buffer.from(text).toString("base64") } });
const core = () => ({ warnings: [], warning(m) { this.warnings.push(m); }, info() {} });

test("the pinned ref is a 40-hex commit SHA, never a branch", () => {
	assert.match(SKILLS_REF, /^[0-9a-f]{40}$/);
	assert.equal(SKILLS_REF, "5e30fa5c867ba6777c37e4206babfd08049c396f");
	assert.equal(`${SKILLS_OWNER}/${SKILLS_REPO}`, "hashicorp/agent-skills");
});

test("fetches exactly the two skills at the pinned SHA and writes them under hashicorp-skills/", async () => {
	const dir = makeDir();
	const { github, calls } = fakeGithub((p) => file(`content of ${p.path}`));
	await fetchSkills({ github, core: core(), outDir: dir });
	assert.deepEqual(
		calls.map((c) => [c.owner, c.repo, c.path, c.ref]),
		[
			["hashicorp", "agent-skills", "plugins/terraform/skills/provider-resources/SKILL.md", SKILLS_REF],
			["hashicorp", "agent-skills", "plugins/terraform/skills/provider-test-patterns/SKILL.md", SKILLS_REF],
		],
	);
	assert.deepEqual(fs.readdirSync(path.join(dir, "hashicorp-skills")).sort(), ["provider-resources.md", "provider-test-patterns.md"]);
	assert.match(fs.readFileSync(path.join(dir, "hashicorp-skills/provider-resources.md"), "utf8"), /provider-resources\/SKILL\.md/);
	assert.match(fs.readFileSync(path.join(dir, "pr.md"), "utf8"), /HashiCorp skills: available/);
	assert.doesNotMatch(fs.readFileSync(path.join(dir, "EMIT.md"), "utf8"), /unavailable/);
});

test("a failed fetch does not throw and is recorded in pr.md and EMIT.md as partial coverage", async () => {
	const dir = makeDir();
	const c = core();
	const { github } = fakeGithub(() => {
		throw Object.assign(new Error("boom"), { status: 500 });
	});
	await fetchSkills({ github, core: c, outDir: dir });
	for (const name of ["pr.md", "EMIT.md"]) {
		const text = fs.readFileSync(path.join(dir, name), "utf8");
		assert.match(text, /HashiCorp skills.*unavailable/s, name);
		assert.match(text, /partial coverage/, name);
	}
	assert.equal(fs.existsSync(path.join(dir, "hashicorp-skills", "provider-resources.md")), false);
	assert.ok(c.warnings.length > 0);
});

test("one failing skill still writes the other and names the missing one", async () => {
	const dir = makeDir();
	const { github } = fakeGithub((p) => {
		if (p.path.includes("provider-test-patterns")) throw Object.assign(new Error("nope"), { status: 404 });
		return file("resources");
	});
	await fetchSkills({ github, core: core(), outDir: dir });
	assert.ok(fs.existsSync(path.join(dir, "hashicorp-skills/provider-resources.md")));
	assert.ok(!fs.existsSync(path.join(dir, "hashicorp-skills/provider-test-patterns.md")));
	assert.match(fs.readFileSync(path.join(dir, "pr.md"), "utf8"), /unavailable: provider-test-patterns\./);
});

test("a directory, a non-base64 payload or an oversized file counts as unavailable", async () => {
	for (const bad of [
		{ data: [] },
		{ data: { type: "file", encoding: "none", content: "" } },
		file("x".repeat(300 * 1024)),
	]) {
		const dir = makeDir();
		const { github } = fakeGithub(() => bad);
		await fetchSkills({ github, core: core(), outDir: dir });
		assert.match(fs.readFileSync(path.join(dir, "pr.md"), "utf8"), /unavailable/);
		assert.equal(fs.existsSync(path.join(dir, "hashicorp-skills", "provider-resources.md")), false);
	}
});

test("without pr-context it fetches nothing and does not throw", async () => {
	const dir = path.join(os.tmpdir(), `hc-skills-missing-${process.pid}-${Date.now()}`);
	const { github, calls } = fakeGithub(() => file("x"));
	await fetchSkills({ github, core: core(), outDir: dir });
	assert.equal(calls.length, 0);
	assert.equal(fs.existsSync(dir), false);
});

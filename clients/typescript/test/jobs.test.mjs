// node --test, against the built package (dist/): a typed job into a run's input and a run's output into its typed
// message (helpers/jobs.ts). What each becomes is in clients/testdata/jobs.json, the same for every client's helper.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { create, equals, fromJson, toJson } from '@bufbuild/protobuf';

const pkg = fileURLToPath(new URL('..', import.meta.url));
const { requests, answers, refused } = JSON.parse(readFileSync(join(pkg, '..', 'testdata', 'jobs.json'), 'utf8'));
const load = () => import('../dist/index.js');

/** The package's schema of a message by its full name. */
const schemaOf = (api, typeName) => Object.values(api).find((each) => each?.kind === 'message' && each.typeName === typeName);

test('a typed message becomes the value that a run takes, and reads back equal', async () => {
	const api = await load();
	assert.equal(requests.length, 9);
	for (const { name, type, message, value } of requests) {
		const schema = schemaOf(api, type);
		assert.ok(schema, `${type} is not in the package`);
		const typed = fromJson(schema, message);
		const input = api.toWorkflowInput(schema, typed);
		assert.ok(equals(api.NestedParamValueSchema, input, fromJson(api.NestedParamValueSchema, value)),
			`${name}: ${JSON.stringify(toJson(api.NestedParamValueSchema, input))}`);
		assert.ok(equals(schema, api.fromWorkflowOutput(schema, input), typed), `${name}: another message comes back`);
	}
});

test('a plain object is enough for a request, and it fits ExecuteWorkflow', async () => {
	const api = await load();
	const request = create(api.ExecuteWorkflowRequestSchema, {
		workflowVariantId: 'VARIANT',
		workflowInput: { main: api.toWorkflowInput(api.BaseVideoGenerationInputSchema, { prompt: 'A quiet harbour at dawn.', numFrames: 243 }) },
	});
	assert.deepEqual(toJson(api.ExecuteWorkflowRequestSchema, request).workflowInput, {
		main: { mapLiteral: { map: { prompt: { literal: { stringValue: 'A quiet harbour at dawn.' } }, num_frames: { literal: { int32Value: 243 } } } } },
	});
});

test("a run's output becomes its typed message, and what this version does not know is skipped", async () => {
	const api = await load();
	assert.equal(answers.length, 4);
	for (const { name, type, value, message } of answers) {
		const schema = schemaOf(api, type);
		const output = api.fromWorkflowOutput(schema, fromJson(api.NestedParamValueSchema, value));
		assert.ok(equals(schema, output, fromJson(schema, message)), `${name}: ${JSON.stringify(toJson(schema, output))}`);
	}
	const video = api.fromWorkflowOutput(api.BaseVideoGenerationOutputSchema, fromJson(api.NestedParamValueSchema, answers[0].value));
	assert.equal(video.inferenceOutput?.video?.id, 'FILE');
	assert.deepEqual(video.warnings.map(({ code }) => code), ['INFERENCE_MODE_FALLBACK']);
});

test('an output that is not there throws, and never reads as an empty message', async () => {
	const api = await load();
	const missing = /no output to read as voplica\.types\.ai\.video\.BaseVideoGenerationOutput: a run has its outputs once its status is COMPLETED/;
	assert.throws(() => api.fromWorkflowOutput(api.BaseVideoGenerationOutputSchema, create(api.GetWorkflowExecutionResponseSchema).workflowOutput.data), missing);
	assert.throws(() => api.fromWorkflowOutput(api.BaseVideoGenerationOutputSchema, create(api.NestedParamValueSchema)), missing);
});

test('a value that is no message throws, and never reads as an empty one', async () => {
	const api = await load();
	assert.equal(refused.length, 7);
	for (const { name, type, value } of refused) {
		const [schema, output] = [schemaOf(api, type), fromJson(api.NestedParamValueSchema, value)];
		assert.throws(() => api.fromWorkflowOutput(schema, output), undefined, name);
	}
});

test('the helper has a path of its own, and the root exports the same functions', async () => {
	const [api, jobs] = await Promise.all([load(), import('../dist/jobs.js')]);
	assert.deepEqual(Object.keys(jobs).sort(), ['fromWorkflowOutput', 'toWorkflowInput']);
	for (const [name, value] of Object.entries(jobs)) assert.equal(api[name], value, name);
});

test("the README's job compiles against the package, and a misspelt field does not", () => {
	const readme = readFileSync(join(pkg, 'README.md'), 'utf8');
	const section = readme.slice(readme.indexOf('\n## A job\n'));
	const example = /```ts\n([\s\S]*?)```/.exec(section)?.[1];
	assert.ok(example?.includes('toWorkflowInput') && example.includes('fromWorkflowOutput'), 'README: "A job" has no example');
	// It asks until the run has ended: a run that somebody stops is CANCELLING first, which is no end.
	assert.match(example, /\[JobStatus\.COMPLETED, JobStatus\.FAILED, JobStatus\.CANCELLED\]/);
	assert.doesNotMatch(example, /JobStatus\.(?:PENDING|RUNNING|CANCELLING)/);
	assert.match(example, /waitSeconds: 60/);
	const tmp = mkdtempSync(join(tmpdir(), 'voplica-readme-'));
	try {
		mkdirSync(join(tmp, 'node_modules', '@voplica'), { recursive: true });
		symlinkSync(pkg, join(tmp, 'node_modules', '@voplica', 'connect'), 'dir');
		for (const dependency of ['@bufbuild/protobuf', '@connectrpc/connect']) {
			mkdirSync(dirname(join(tmp, 'node_modules', dependency)), { recursive: true });
			symlinkSync(join(pkg, 'node_modules', dependency), join(tmp, 'node_modules', dependency), 'dir');
		}
		writeFileSync(join(tmp, 'package.json'), '{ "type": "module" }\n');
		// The transport is the one of the README's first example.
		const given = 'import type { Transport } from "@connectrpc/connect";\ndeclare const transport: Transport;\n';
		const compilerOptions = { target: 'ES2022', module: 'NodeNext', moduleResolution: 'NodeNext', strict: true, noEmit: true, skipLibCheck: true, types: [], lib: ['ES2022', 'DOM'] };
		const compile = (source) => {
			writeFileSync(join(tmp, 'job.ts'), given + source);
			writeFileSync(join(tmp, 'tsconfig.json'), JSON.stringify({ compilerOptions, files: ['job.ts'] }));
			return spawnSync(process.execPath, [join(pkg, 'node_modules', 'typescript', 'bin', 'tsc'), '-p', join(tmp, 'tsconfig.json')], { cwd: tmp, encoding: 'utf8' });
		};
		const run = compile(example);
		assert.equal(run.status, 0, `${run.stdout}${run.stderr}`);
		assert.ok(example.includes('numFrames:'));
		const misspelt = compile(example.replace('numFrames:', 'numFrame:'));
		assert.match(misspelt.stdout, /'numFrame' does not exist|Did you mean to write 'numFrames'/);
	} finally {
		rmSync(tmp, { recursive: true, force: true });
	}
});

test('the barrel exports a helper, and refuses one whose name a generated module has', async () => {
	const { copyHelpers, generateBarrel } = await import('../scripts/barrel.mjs');
	const tmp = mkdtempSync(join(tmpdir(), 'barrel-helpers-'));
	try {
		const [src, helpers] = ['src', 'helpers'].map((name) => join(tmp, name));
		mkdirSync(src);
		mkdirSync(helpers);
		writeFileSync(join(src, 'x_pb.ts'), '// @generated from file x.proto (package acme.x, syntax proto3)\nexport type X = {};\n');
		assert.deepEqual(copyHelpers(join(tmp, 'none'), src), []);
		writeFileSync(join(helpers, 'jobs.ts'), 'export function toX() {}\n');
		assert.deepEqual(copyHelpers(helpers, src), ['jobs.ts']);
		assert.match(generateBarrel(src, ['jobs.ts']), /^export \* from "\.\/x_pb\.js";\nexport \* from "\.\/jobs\.js";$/m);
		writeFileSync(join(src, 'jobs.ts'), 'export function X() {}\n');
		assert.throws(() => generateBarrel(src, ['jobs.ts']), /the root would export "X" from both x_pb\.ts and jobs\.ts/);
	} finally {
		rmSync(tmp, { recursive: true, force: true });
	}
});

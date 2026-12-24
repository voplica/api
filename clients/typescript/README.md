# @voplica/connect

The Voplica API for TypeScript: every message, enum and service of the published protobuf definitions, generated with
[protobuf-es](https://github.com/bufbuild/protobuf-es), for [Connect](https://connectrpc.com) clients in Node and in
bundlers. ES modules; `require()` works on Node 22.12 or later.

The documentation: https://docs.voplica.com/clients/

## Install

From npmjs.com, with no `.npmrc` and no token, install the package, Connect and its Node transport:

```sh
npm install @voplica/connect @connectrpc/connect @connectrpc/connect-node
```

The package is also published to GitHub Packages, which needs a GitHub token with the `read:packages` scope even for a
public package. To install from there, put these two lines in your project's `.npmrc`, with the token in the `GITHUB_TOKEN`
environment variable, and run the same `npm install`:

```ini
@voplica:registry=https://npm.pkg.github.com
//npm.pkg.github.com/:_authToken=${GITHUB_TOKEN}
```

## A client

Every service of the API is exported from the package root. A key goes in the `Authorization` header of every call; an
interceptor adds it. API keys are for server-side use, never in a browser page.

```ts
import { createClient, type Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-node";
import { PaymentService } from "@voplica/connect";

const apiKey = process.env.VOPLICA_API_KEY;
if (!apiKey) throw new Error("Set VOPLICA_API_KEY to your Voplica API key");

const authorization: Interceptor = (next) => (request) => {
  request.header.set("Authorization", `Bearer ${apiKey}`);
  return next(request);
};

const transport = createConnectTransport({
  baseUrl: "https://api.voplica.com",
  httpVersion: "1.1",
  useBinaryFormat: false, // JSON, the protocol the documentation describes
  interceptors: [authorization],
});

const payments = createClient(PaymentService, transport);
const { billingInfo } = await payments.getBillingInfo({});
console.log(billingInfo);
```

A failed call throws a `ConnectError`; branch on its `code`:

```ts
import { Code, ConnectError } from "@connectrpc/connect";

try {
  await payments.getBillingInfo({});
} catch (error) {
  if (error instanceof ConnectError && error.code === Code.Unauthenticated) {
    // the key is unknown, revoked or expired
  }
  throw error;
}
```

## A job

A video, an image or a sound is made by a run of a workflow. Its request and its answer have types of their own, such as
`BaseVideoGenerationInput` and `BaseVideoGenerationOutput`: the editor completes the fields, and a misspelt one doesn't
compile. A run itself takes and answers values that fit every workflow, so two functions stand between:
`toWorkflowInput` for a request, `fromWorkflowOutput` for an answer. With the `transport` of the client above:

```ts
import { createClient } from "@connectrpc/connect";
import {
  BaseVideoGenerationInputSchema,
  BaseVideoGenerationOutputSchema,
  fromWorkflowOutput,
  JobStatus,
  toWorkflowInput,
  VisibilityType,
  WorkflowExecutionService,
  WorkflowVariantService,
} from "@voplica/connect";

const workflows = createClient(WorkflowVariantService, transport);
const runs = createClient(WorkflowExecutionService, transport);

const { workflowVariant } = await workflows.getWorkflowVariant({
  attribute: { case: "idempotencyKey", value: "workflow.video.gen.enriched.v1" },
});
const { workflowExecutionId } = await runs.executeWorkflow({
  workflowVariantId: workflowVariant?.variantId,
  visibility: VisibilityType.PRIVATE,
  workflowInput: {
    main: toWorkflowInput(BaseVideoGenerationInputSchema, {
      prompt: "A paper boat drifts on a calm pond at dawn.",
      numFrames: 243, // 10 seconds
    }),
  },
});

const ended = new Set<JobStatus | undefined>([JobStatus.COMPLETED, JobStatus.FAILED, JobStatus.CANCELLED]);
// Each call answers when the run has ended, and after 60 seconds at the latest.
const look = { workflowExecutionId, waitSeconds: 60 };
let run = await runs.getWorkflowExecution(look);
while (!ended.has(run.workflowExecution?.status)) {
  await new Promise((resolve) => setTimeout(resolve, 5000));
  run = await runs.getWorkflowExecution(look);
}

if (run.workflowExecution?.status === JobStatus.COMPLETED) {
  const { inferenceOutput, warnings } = fromWorkflowOutput(BaseVideoGenerationOutputSchema, run.workflowOutput.data);
  console.log("The video's file:", inferenceOutput?.video?.id);
  for (const { code, message } of warnings) console.log(code, message);
} else {
  console.error(run.messages);
}
```

`fromWorkflowOutput` skips the fields that your version of the package doesn't know, and throws when the output is not
there. [The jobs](https://docs.voplica.com/video/text-to-video/) in the documentation name each workflow, its inputs and
its outputs.

## Names

The root exports every name of every generated module. When two protobuf packages declare the same name, the root
exports each under its package's last segment in PascalCase: `MPAFilter` of `voplica.api.ai.dataset` is
`DatasetMPAFilter` at the root, and `MPAFilter` of `voplica.api.character` is `CharacterMPAFilter` (with their schemas
`DatasetMPAFilterSchema` and `CharacterMPAFilterSchema`). A later version can share a name that is unique today, and
the root then renames it the same way. Each module imported by its own path keeps its plain names in every version:

```ts
import { MPAFilterSchema } from "@voplica/connect/voplica/api/ai/dataset/dataset_pb";
```

## Versions and licence

The package's version is the API's version (`VERSION` at the root of [voplica/api](https://github.com/voplica/api)).
Licensed under the Apache License 2.0.

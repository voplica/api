package com.voplica.client;

import com.google.protobuf.Message;
import com.google.protobuf.util.JsonFormat;
import com.voplica.api.workflow.ExecuteWorkflowRequest;
import com.voplica.api.workflow.ExecuteWorkflowResponse;
import com.voplica.api.workflow.GetWorkflowExecutionRequest;
import com.voplica.api.workflow.GetWorkflowExecutionResponse;
import com.voplica.api.workflow.GetWorkflowVariantRequest;
import com.voplica.api.workflow.GetWorkflowVariantResponse;
import com.voplica.client.Jobs;
import com.voplica.types.ai.video.BaseVideoGenerationInput;
import com.voplica.types.ai.video.BaseVideoGenerationOutput;
import com.voplica.types.base.JobStatus;
import com.voplica.types.base.VisibilityType;
import java.io.IOException;

/** The job of README.md ("A job"), compiled here so that it keeps compiling, over a stand-in for the HTTP call. */
class JobExample {
    /** Sends the JSON body of a request to a method, and returns the JSON of its answer. */
    interface Transport {
        String post(String method, String body) throws IOException, InterruptedException;
    }

    private final Transport transport;
    long waitMillis = 5000;

    JobExample(Transport transport) {
        this.transport = transport;
    }

    private void call(String method, Message request, Message.Builder response) throws IOException, InterruptedException {
        JsonFormat.parser().ignoringUnknownFields().merge(transport.post(method, JsonFormat.printer().print(request)), response);
    }

    // README example: begin
    BaseVideoGenerationOutput makeVideo(BaseVideoGenerationInput video) throws IOException, InterruptedException {
        GetWorkflowVariantResponse.Builder workflow = GetWorkflowVariantResponse.newBuilder();
        call("voplica.api.workflow.WorkflowVariantService/GetWorkflowVariant",
                GetWorkflowVariantRequest.newBuilder().setIdempotencyKey("workflow.video.gen.enriched.v1").build(), workflow);

        ExecuteWorkflowResponse.Builder started = ExecuteWorkflowResponse.newBuilder();
        call("voplica.api.workflow.WorkflowExecutionService/ExecuteWorkflow", ExecuteWorkflowRequest.newBuilder()
                .setWorkflowVariantId(workflow.getWorkflowVariant().getVariantId())
                .setVisibility(VisibilityType.PRIVATE)
                .putWorkflowInput("main", Jobs.toWorkflowInput(video))
                .build(), started);

        // Each call answers when the run has ended, and after 60 seconds at the latest.
        GetWorkflowExecutionRequest look = GetWorkflowExecutionRequest.newBuilder()
                .setWorkflowExecutionId(started.getWorkflowExecutionId()).setWaitSeconds(60).build();
        while (true) {
            GetWorkflowExecutionResponse.Builder run = GetWorkflowExecutionResponse.newBuilder();
            call("voplica.api.workflow.WorkflowExecutionService/GetWorkflowExecution", look, run);
            JobStatus status = run.getWorkflowExecution().getStatus();
            if (status == JobStatus.COMPLETED) {
                return Jobs.fromWorkflowOutput(run.getWorkflowOutputMap().get("data"), BaseVideoGenerationOutput.getDefaultInstance());
            }
            if (status == JobStatus.FAILED || status == JobStatus.CANCELLED) {
                throw new IllegalStateException("the run ended as " + status + ": " + run.getMessagesList());
            }
            Thread.sleep(waitMillis);
        }
    }
    // README example: end
}

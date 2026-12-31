package com.voplica.client;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.google.protobuf.InvalidProtocolBufferException;
import com.google.protobuf.Message;
import com.google.protobuf.Struct;
import com.google.protobuf.Value;
import com.google.protobuf.util.JsonFormat;
import com.voplica.api.workflow.GetWorkflowExecutionResponse;
import com.voplica.types.ai.audio.BaseAudioGenerationInput;
import com.voplica.types.ai.audio.TtsOutput;
import com.voplica.types.ai.image.BaseImageGenerationInput;
import com.voplica.types.ai.video.BaseVideoGenerationInput;
import com.voplica.types.ai.video.BaseVideoGenerationOutput;
import com.voplica.types.ai.video.VideoEditInput;
import com.voplica.types.ai.video.VideoRefineOutput;
import com.voplica.types.ai.video.VideoRefinementParams;
import com.voplica.types.base.NestedParamValue;
import com.voplica.types.image.ImageScale;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;
import java.util.function.Function;
import java.util.stream.Collectors;
import java.util.stream.Stream;
import org.junit.jupiter.api.Test;

/**
 * {@link Jobs}: a typed job into a run's input and a run's output into its typed message. What each becomes is in
 * clients/testdata/jobs.json, the same for every client's helper.
 */
class JobsTest {
    private static final Path JOBS = Path.of(System.getProperty("voplica.jobs"));
    private static final Map<String, Message> TYPES = Stream.<Message>of(
                    BaseVideoGenerationInput.getDefaultInstance(), VideoRefinementParams.getDefaultInstance(),
                    BaseImageGenerationInput.getDefaultInstance(), VideoEditInput.getDefaultInstance(),
                    ImageScale.getDefaultInstance(), BaseAudioGenerationInput.getDefaultInstance(),
                    BaseVideoGenerationOutput.getDefaultInstance(), TtsOutput.getDefaultInstance(),
                    VideoRefineOutput.getDefaultInstance())
            .collect(Collectors.toMap(type -> type.getDescriptorForType().getFullName(), Function.identity()));

    /** A case of the file: its typed message (an empty one where the value is refused), and the value that a run takes or answers. */
    private record Job(String name, Message message, NestedParamValue value) {
    }

    private static List<Job> jobs(String kind) throws IOException {
        Struct.Builder file = Struct.newBuilder();
        JsonFormat.parser().merge(Files.readString(JOBS), file);
        List<Job> jobs = new java.util.ArrayList<>();
        for (Value each : file.getFieldsOrThrow(kind).getListValue().getValuesList()) {
            Map<String, Value> fields = each.getStructValue().getFieldsMap();
            String type = fields.get("type").getStringValue();
            assertNotNull(TYPES.get(type), "no " + type + " in this test's TYPES");
            jobs.add(new Job(fields.get("name").getStringValue(),
                    fields.containsKey("message") ? read(fields.get("message"), TYPES.get(type)) : TYPES.get(type),
                    read(fields.get("value"), NestedParamValue.getDefaultInstance())));
        }
        return jobs;
    }

    @SuppressWarnings("unchecked")
    private static <T extends Message> T read(Value json, T type) throws InvalidProtocolBufferException {
        Message.Builder message = type.newBuilderForType();
        JsonFormat.parser().merge(JsonFormat.printer().print(json), message);
        return (T) message.build();
    }

    @Test
    void aTypedMessageBecomesTheValueThatARunTakesAndReadsBackEqual() throws IOException {
        List<Job> requests = jobs("requests");
        assertEquals(9, requests.size());
        for (Job request : requests) {
            NestedParamValue input = Jobs.toWorkflowInput(request.message());
            assertEquals(request.value(), input, request.name());
            assertEquals(request.message(), Jobs.fromWorkflowOutput(input, request.message().getDefaultInstanceForType()), request.name());
        }
    }

    @Test
    void anOutputBecomesItsTypedMessageAndWhatThisVersionDoesNotKnowIsSkipped() throws IOException {
        List<Job> answers = jobs("answers");
        assertEquals(4, answers.size());
        for (Job answer : answers) {
            assertEquals(answer.message(), Jobs.fromWorkflowOutput(answer.value(), answer.message().getDefaultInstanceForType()), answer.name());
        }
        BaseVideoGenerationOutput video = Jobs.fromWorkflowOutput(answers.get(0).value(), BaseVideoGenerationOutput.getDefaultInstance());
        assertEquals("FILE", video.getInferenceOutput().getVideo().getId());
        assertEquals("INFERENCE_MODE_FALLBACK", video.getWarnings(0).getCode());
    }

    @Test
    void anOutputThatIsNotThereThrowsAndNeverReadsAsAnEmptyMessage() {
        NestedParamValue missing = GetWorkflowExecutionResponse.getDefaultInstance().getWorkflowOutputMap().get("data");
        for (NestedParamValue value : new NestedParamValue[] {missing, NestedParamValue.getDefaultInstance()}) {
            IllegalArgumentException refused = assertThrows(IllegalArgumentException.class,
                    () -> Jobs.fromWorkflowOutput(value, BaseVideoGenerationOutput.getDefaultInstance()));
            assertEquals("no output to read as voplica.types.ai.video.BaseVideoGenerationOutput: "
                    + "a run has its outputs once its status is COMPLETED", refused.getMessage());
        }
    }

    @Test
    void aValueThatIsNoMessageThrowsAndNeverReadsAsAnEmptyOne() throws IOException {
        List<Job> refused = jobs("refused");
        assertEquals(7, refused.size());
        for (Job each : refused) {
            assertThrows(InvalidProtocolBufferException.class,
                    () -> Jobs.fromWorkflowOutput(each.value(), each.message()), each.name());
        }
    }

    @Test
    void theReadmesJobIsTheOneOfThisTest() throws IOException {
        List<String> readme = Files.readAllLines(JOBS.resolveSibling("../java/README.md").normalize());
        int section = readme.indexOf("## A job");
        assertTrue(section > 0, "README.md has no section \"A job\"");
        List<String> after = readme.subList(section, readme.size());
        int open = after.indexOf("```java");
        List<String> block = after.subList(open + 1, open + 1 + after.subList(open + 1, after.size()).indexOf("```"));
        List<String> source = Files.readAllLines(JOBS.resolveSibling("../java/src/test/java/com/voplica/client/JobExample.java").normalize());
        List<String> imports = source.stream().filter(line -> line.startsWith("import ")).toList();
        List<String> job = source.subList(source.indexOf("    // README example: begin") + 1, source.indexOf("    // README example: end"));
        assertTrue(imports.containsAll(block.stream().filter(line -> line.startsWith("import ")).toList()), "README.md imports what the example does not");
        assertEquals(stripped(job), stripped(block.stream().filter(line -> !line.startsWith("import ")).toList()));
    }

    private static List<String> stripped(List<String> lines) {
        return lines.stream().map(String::strip).filter(line -> !line.isEmpty()).toList();
    }

    @Test
    void theReadmesJobRunsAsItStands() throws Exception {
        List<String> sent = new java.util.ArrayList<>();
        JobExample example = new JobExample((method, body) -> {
            sent.add(method.substring(method.lastIndexOf('/') + 1));
            assertEquals(sent.size() > 2, body.contains("\"waitSeconds\": 60"), "a call that reads the run waits for its end");
            return switch (sent.size()) {
                case 1 -> "{\"workflowVariant\": {\"variantId\": \"VARIANT\"}}";
                case 2 -> "{\"workflowExecutionId\": \"RUN\"}";
                case 3 -> "{\"workflowExecution\": {\"status\": \"RUNNING\"}}";
                default -> "{\"workflowExecution\": {\"status\": \"COMPLETED\"}, \"workflowOutput\": {\"data\": "
                        + JsonFormat.printer().print(jobs("answers").get(0).value()) + "}}";
            };
        });
        example.waitMillis = 1;
        BaseVideoGenerationOutput output = example.makeVideo(BaseVideoGenerationInput.newBuilder().setPrompt("A paper boat.").build());
        assertEquals(List.of("GetWorkflowVariant", "ExecuteWorkflow", "GetWorkflowExecution", "GetWorkflowExecution"), sent);
        assertEquals("FILE", output.getInferenceOutput().getVideo().getId());
    }

    /** A run that somebody stops is CANCELLING first, which is no end: the job goes on asking. */
    @Test
    void theReadmesJobAsksUntilTheRunHasEnded() {
        java.util.Iterator<String> answers = List.of("{\"workflowVariant\": {\"variantId\": \"VARIANT\"}}", "{\"workflowExecutionId\": \"RUN\"}",
                "{\"workflowExecution\": {\"status\": \"PENDING\"}}", "{\"workflowExecution\": {\"status\": \"CANCELLING\"}}",
                "{\"workflowExecution\": {\"status\": \"CANCELLED\"}}").iterator();
        JobExample example = new JobExample((method, body) -> answers.next());
        example.waitMillis = 1;
        IllegalStateException ended = assertThrows(IllegalStateException.class, () -> example.makeVideo(BaseVideoGenerationInput.getDefaultInstance()));
        assertEquals("the run ended as CANCELLED: []", ended.getMessage());
        assertTrue(!answers.hasNext(), "every answer was asked for");
    }
}

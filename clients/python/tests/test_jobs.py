"""unittest: voplica.jobs (helpers/jobs.py), a typed job into a run's input and a run's output into its typed message. What
each becomes is in clients/testdata/jobs.json, the same for every client's helper."""
import contextlib
import importlib
import io
import json
import re
import unittest

from google.protobuf import json_format, message_factory
from google.protobuf.descriptor import FieldDescriptor
from google.protobuf.timestamp_pb2 import Timestamp

import support
from voplica.api.workflow.workflow_execution_pb2 import ExecuteWorkflowRequest, GetWorkflowExecutionResponse
from voplica.jobs import from_workflow_output, to_workflow_input
from voplica.types.ai.video.generation_pb2 import BaseVideoGenerationInput, BaseVideoGenerationOutput
from voplica.types.base.param_pb2 import NestedParamValue, ParamValue

JOBS = json.loads(support.JOBS.read_text(encoding="utf-8"))
#: The inputs of the workflows that make videos, images and sounds, by the module that holds each.
INPUTS = {
    "voplica.types.ai.video.generation_pb2": ["BaseVideoGenerationInput"],
    "voplica.types.ai.video.video_refine_pb2": ["VideoRefinementParams", "VideoRefineInput"],
    "voplica.types.ai.video.video_edit_pb2": ["VideoEditInput"],
    "voplica.types.ai.video.video_upscale_pb2": ["VideoUpscaleInput"],
    "voplica.types.ai.image.generation_pb2": ["BaseImageGenerationInput", "ImageRefineInput", "ImageSubjectAwareUpscaleInput"],
    "voplica.types.image.image_size_pb2": ["ImageScale"],
    "voplica.types.ai.audio.tts_gen_pb2": ["TtsInput", "TtsDialogueInput", "VoiceCreateInput"],
    "voplica.types.ai.audio.generation_pb2": ["BaseAudioGenerationInput"],
    "voplica.types.ai.audio.music_writing_pb2": ["MusicWritingRequest"],
}
#: What the same workflows answer.
OUTPUTS = {
    "voplica.types.ai.video.generation_pb2": ["BaseVideoGenerationOutput"],
    "voplica.types.ai.video.video_refine_pb2": ["VideoRefineOutput"],
    "voplica.types.ai.video.video_edit_pb2": ["VideoEditOutput"],
    "voplica.types.ai.video.video_upscale_pb2": ["VideoUpscaleOutput"],
    "voplica.types.ai.image.generation_pb2": ["BaseImageGenerationOutput", "ImageRefineOutput", "ImageSubjectAwareUpscaleOutput"],
    "voplica.types.ai.audio.tts_gen_pb2": ["TtsOutput", "TtsDialogueOutput", "VoiceCreateOutput"],
    "voplica.types.ai.audio.generation_pb2": ["BaseAudioGenerationOutput"],
    "voplica.types.ai.audio.music_writing_pb2": ["MusicWritingResult"],
}


def message_type(full_name):
    """The class of a message by its full name, its module imported."""
    for proto in support.proto_files():
        importlib.import_module(support.module_name(proto))
    from google.protobuf import descriptor_pool

    return message_factory.GetMessageClass(descriptor_pool.Default().FindMessageTypeByName(full_name))


def filled(message, turn, seen, depth=0):
    """Sets every field of the message, those of its messages too: of a oneof the field whose turn it is."""
    for field in message.DESCRIPTOR.fields:
        oneof = field.containing_oneof
        if oneof is not None and not oneof.name.startswith("_") and oneof.fields[turn % len(oneof.fields)] is not field:
            continue
        if field.message_type is not None and depth > 4:
            continue
        seen.add(field.full_name)
        number = len(seen)
        repeated = field.is_repeated
        if field.message_type is not None:
            for _ in range(2 if repeated else 1):
                filled(getattr(message, field.name).add() if repeated else getattr(message, field.name), turn, seen, depth + 1)
            if not repeated:
                getattr(message, field.name).SetInParent()
            continue
        if field.enum_type is not None:
            numbers = [value.number for value in field.enum_type.values if value.number]
            value = numbers[number % len(numbers)]
        else:
            value = {
                FieldDescriptor.CPPTYPE_STRING: b"\x00\xff" if field.type == FieldDescriptor.TYPE_BYTES else f'text {number} "é"',
                FieldDescriptor.CPPTYPE_BOOL: False,
                FieldDescriptor.CPPTYPE_FLOAT: number + 0.5,
                FieldDescriptor.CPPTYPE_DOUBLE: float(number),
                FieldDescriptor.CPPTYPE_INT64: 2**40 + number,
                FieldDescriptor.CPPTYPE_UINT64: 2**40 + number,
            }.get(field.cpp_type, number)
        if repeated:
            getattr(message, field.name).extend([value, value])
        else:
            setattr(message, field.name, value)


class Jobs(unittest.TestCase):
    maxDiff = None

    def test_a_typed_message_becomes_the_value_that_a_run_takes_and_reads_back_equal(self):
        self.assertEqual(len(JOBS["requests"]), 5)
        for case in JOBS["requests"]:
            with self.subTest(case["name"]):
                of_type = message_type(case["type"])
                message = json_format.ParseDict(case["message"], of_type())
                value = to_workflow_input(message)
                self.assertEqual(value, json_format.ParseDict(case["value"], NestedParamValue()))
                self.assertEqual(from_workflow_output(value, of_type), message)

    def test_every_field_of_every_input_and_output_arrives(self):
        fields = set()
        for module, names in (*INPUTS.items(), *OUTPUTS.items()):
            for name in names:
                of_type = getattr(importlib.import_module(module), name)
                for turn in range(7):  # the largest oneof below them has seven fields
                    message = of_type()
                    filled(message, turn, fields)
                    self.assertEqual(from_workflow_output(to_workflow_input(message), of_type), message, f"{name}, turn {turn}")
        self.assertGreater(len(fields), 250, "the fields are set")

    def test_an_output_becomes_its_typed_message_and_what_this_version_does_not_know_is_skipped(self):
        self.assertEqual(len(JOBS["answers"]), 4)
        for case in JOBS["answers"]:
            with self.subTest(case["name"]):
                of_type = message_type(case["type"])
                output = from_workflow_output(json_format.ParseDict(case["value"], NestedParamValue()), of_type)
                self.assertEqual(output, json_format.ParseDict(case["message"], of_type()))

    def test_an_output_that_is_not_there_raises_and_never_reads_as_an_empty_message(self):
        # protobuf's Python maps answer an empty value for a name that they do not hold
        with self.assertRaisesRegex(ValueError, r"no output to read as voplica\.types\.ai\.video\.BaseVideoGenerationOutput: "
                                                r"a run has its outputs once its status is COMPLETED"):
            from_workflow_output(GetWorkflowExecutionResponse().workflow_output["data"], BaseVideoGenerationOutput)

    def test_a_value_that_is_no_message_raises_and_never_reads_as_an_empty_one(self):
        # json_format alone walks the letters of a text and the items of a list as names, and skips each as unknown
        self.assertEqual(len(JOBS["refused"]), 7)
        for case in JOBS["refused"]:
            value, of_type = json_format.ParseDict(case["value"], NestedParamValue()), message_type(case["type"])
            with self.subTest(case["name"]), self.assertRaisesRegex(ValueError, r"cannot be read as voplica\.types\.ai\."):
                from_workflow_output(value, of_type)

    def test_a_member_with_a_json_form_of_its_own_is_read(self):
        value = ParamValue(timestamp_value=Timestamp(seconds=1798084800))  # a text in JSON
        self.assertEqual(from_workflow_output(to_workflow_input(value), ParamValue), value)

    def test_a_misspelt_field_is_an_error_before_anything_is_sent(self):
        with self.assertRaisesRegex(ValueError, "num_frame"):
            BaseVideoGenerationInput(prompt="A quiet harbour at dawn.", num_frame=243)

    def test_the_readmes_job_runs_as_it_stands(self):
        """README.md's second example, with a stand-in for the `call` of the first: nothing leaves the machine."""
        blocks = re.findall(r"```python\n(.*?)```", (support.PACKAGE_DIR / "README.md").read_text(encoding="utf-8"), re.S)
        self.assertEqual(len(blocks), 2, "README.md: the first call and the job")
        sent, answers = [], iter([
            {"workflowVariant": {"variantId": "VARIANT"}},
            {"workflowExecutionId": "RUN"},
            {"workflowExecution": {"status": "RUNNING"}},
            {"workflowExecution": {"status": "COMPLETED"}, "workflowOutput": {"data": JOBS["answers"][0]["value"]}},
        ])

        def call(method, request, response):
            sent.append((method, json_format.MessageToDict(request)))
            return json_format.ParseDict(next(answers), response)

        printed, waits = io.StringIO(), []
        source = blocks[1].replace("import time\n", "")
        self.assertNotEqual(source, blocks[1])
        with contextlib.redirect_stdout(printed):
            exec(source, {"call": call, "time": type("Clock", (), {"sleep": staticmethod(waits.append)})})  # noqa: S102
        self.assertEqual([method.rpartition("/")[2] for method, _ in sent],
                         ["GetWorkflowVariant", "ExecuteWorkflow", "GetWorkflowExecution", "GetWorkflowExecution"])
        self.assertEqual([request for _, request in sent[2:]], [{"workflowExecutionId": "RUN", "waitSeconds": 60}] * 2)
        started = sent[1][1]
        self.assertEqual((started["workflowVariantId"], started["visibility"]), ("VARIANT", "PRIVATE"))
        request = json_format.ParseDict(started, ExecuteWorkflowRequest())
        video = from_workflow_output(request.workflow_input["main"], BaseVideoGenerationInput)
        self.assertEqual((video.num_frames, video.prompt), (243, "A paper boat drifts on a calm pond at dawn."))
        self.assertEqual(waits, [5])
        self.assertEqual(printed.getvalue().splitlines(), [
            "The video's file: FILE", "INFERENCE_MODE_FALLBACK Fast mode is not available; it ran in balanced mode."])

    def test_the_readmes_job_asks_until_the_run_has_ended(self):
        """A run that somebody stops is CANCELLING first, which is no end: its last status and its messages come after it."""
        source = re.findall(r"```python\n(.*?)```", (support.PACKAGE_DIR / "README.md").read_text(encoding="utf-8"), re.S)[1].replace("import time\n", "")
        for end in ("CANCELLED", "FAILED"):
            answers = iter([{"workflowVariant": {"variantId": "VARIANT"}}, {"workflowExecutionId": "RUN"}, {"workflowExecution": {"status": "PENDING"}},
                            {"workflowExecution": {"status": "CANCELLING"}},
                            {"workflowExecution": {"status": end}, "messages": [{"message": "This is why."}]}])
            printed, waits = io.StringIO(), []
            with self.subTest(end), contextlib.redirect_stdout(printed):
                exec(source, {"call": lambda method, request, response: json_format.ParseDict(next(answers), response),  # noqa: S102
                              "time": type("Clock", (), {"sleep": staticmethod(waits.append)})})
                self.assertEqual(waits, [5, 5])
                self.assertIn("This is why.", printed.getvalue())


if __name__ == "__main__":
    unittest.main()

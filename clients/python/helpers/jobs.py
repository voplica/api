"""Typed jobs for the runs of the Voplica API.

A run takes its inputs (ExecuteWorkflowRequest.workflow_input) and answers its outputs
(GetWorkflowExecutionResponse.workflow_output) as values that fit every workflow. These two functions turn a typed
message into such a value, and a value into its typed message:

    video = BaseVideoGenerationInput(prompt="A quiet harbour at dawn.")
    request.workflow_input["main"].CopyFrom(to_workflow_input(video))
    ...
    output = from_workflow_output(answer.workflow_output["data"], BaseVideoGenerationOutput)
    print(output.inference_output.video.id, [warning.code for warning in output.warnings])
"""
# Written by hand: scripts/generate.py copies this file into voplica/, beside the generated modules.
from typing import Any, TypeVar

from google.protobuf import json_format
from google.protobuf.descriptor import Descriptor
from google.protobuf.message import Message

from voplica.types.base.param_pb2 import NestedParamValue

__all__ = ["from_workflow_output", "to_workflow_input"]

_M = TypeVar("_M", bound=Message)


def to_workflow_input(message: Message) -> NestedParamValue:
    """A typed message as one input of a run. It is right for every input of every workflow."""
    return _tagged(json_format.MessageToDict(message, preserving_proto_field_name=True))


def from_workflow_output(value: NestedParamValue, message_type: type[_M]) -> _M:
    """One output of a run as its typed message.

    Fields that this version of the package does not know are skipped. ValueError is raised when the output is not there
    (a run has its outputs once its status is COMPLETED), and when a text, a number or a list stands where a message
    belongs. A field with a value of another kind raises google.protobuf.json_format.ParseError.
    """
    if value.WhichOneof("value") is None:
        raise ValueError(f"no output to read as {message_type.DESCRIPTOR.full_name}: a run has its outputs once its status is COMPLETED")
    fields = _plain(value)
    _require_messages(fields, message_type.DESCRIPTOR)
    return json_format.ParseDict(fields, message_type(), ignore_unknown_fields=True)


def _tagged(value: Any) -> NestedParamValue:
    nested = NestedParamValue()
    if isinstance(value, dict):
        nested.map_literal.SetInParent()  # a message without a field is a value too
        for name, member in value.items():
            nested.map_literal.map[name].CopyFrom(_tagged(member))
    elif isinstance(value, list):
        nested.list_literal.values.extend(_tagged(member) for member in value)
    elif isinstance(value, bool):  # before the numbers: a bool is an int in Python
        nested.literal.bool_value = value
    elif isinstance(value, str):
        nested.literal.string_value = value
    elif value == int(value) and abs(value) < 2**31:
        nested.literal.int32_value = int(value)
    else:
        nested.literal.double_value = value
    return nested


def _require_messages(value: Any, message: Descriptor) -> None:
    """ParseDict takes a text or a list for a message without a field: it walks the letters, or the items, as names that it
    does not know. Here that is an error, as in the other clients."""
    if message.file.package == "google.protobuf":  # a type such as Timestamp has a JSON form of its own
        return
    if not isinstance(value, dict):
        raise ValueError(f"a value that is no map cannot be read as {message.full_name}")
    fields = {name: field for field in message.fields for name in (field.name, field.json_name)}
    for name, member in value.items():
        field = fields.get(name)
        if field is None or field.message_type is None or member is None:
            continue
        for each in member if field.is_repeated and isinstance(member, list) else [member]:
            _require_messages(each, field.message_type)


def _plain(value: NestedParamValue) -> Any:
    case = value.WhichOneof("value")
    if case == "map_literal":
        return {name: _plain(member) for name, member in value.map_literal.map.items()}
    if case == "list_literal":
        return [_plain(member) for member in value.list_literal.values]
    # A literal's JSON has one member, such as {"stringValue": "FILE"}.
    return next(iter(json_format.MessageToDict(value.literal).values()), None)

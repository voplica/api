// Written by hand: scripts/barrel.mjs copies this file into src/, beside the generated modules, and the root exports it.
//
// A run takes its inputs (ExecuteWorkflowRequest.workflowInput) and answers its outputs
// (GetWorkflowExecutionResponse.workflowOutput) as values that fit every workflow. These two functions turn a typed
// message into such a value, and a value into its typed message.
import {
	create,
	type DescMessage,
	fromJson,
	type JsonObject,
	type JsonValue,
	type MessageInitShape,
	type MessageShape,
	toJson,
} from "@bufbuild/protobuf";
import { NullValue } from "@bufbuild/protobuf/wkt";
import { type NestedParamValue, NestedParamValueSchema, ParamValueSchema } from "./voplica/types/base/param_pb.js";

/**
 * A typed message as one input of a run. It is right for every input of every workflow:
 *
 *     workflowInput: { main: toWorkflowInput(BaseVideoGenerationInputSchema, { prompt: "A quiet harbour at dawn." }) }
 */
export function toWorkflowInput<Desc extends DescMessage>(schema: Desc, message: MessageInitShape<Desc>): NestedParamValue {
	return tagged(toJson(schema, create(schema, message), { useProtoFieldName: true }));
}

/**
 * One output of a run as its typed message:
 *
 *     const { inferenceOutput, warnings } = fromWorkflowOutput(BaseVideoGenerationOutputSchema, workflowOutput.data);
 *
 * Fields that this version of the package does not know are skipped. An output that is not there throws: a run has its
 * outputs once its status is COMPLETED.
 */
export function fromWorkflowOutput<Desc extends DescMessage>(schema: Desc, value: NestedParamValue | undefined): MessageShape<Desc> {
	if (value?.value.case === undefined) {
		throw new Error(`no output to read as ${schema.typeName}: a run has its outputs once its status is COMPLETED`);
	}
	return fromJson(schema, plain(value), { ignoreUnknownFields: true });
}

function tagged(value: JsonValue): NestedParamValue {
	const nested = (value: MessageInitShape<typeof NestedParamValueSchema>["value"]) => create(NestedParamValueSchema, { value });
	const literal = (value: MessageInitShape<typeof ParamValueSchema>["value"]) => nested({ case: "literal", value: { value } });
	if (typeof value === "string") return literal({ case: "stringValue", value });
	if (typeof value === "boolean") return literal({ case: "boolValue", value });
	if (typeof value === "number") {
		return literal(Number.isInteger(value) && Math.abs(value) < 2 ** 31 ? { case: "int32Value", value } : { case: "doubleValue", value });
	}
	if (value === null) return literal({ case: "nullValue", value: NullValue.NULL_VALUE });
	if (Array.isArray(value)) return nested({ case: "listLiteral", value: { values: value.map(tagged) } });
	return nested({ case: "mapLiteral", value: { map: Object.fromEntries(Object.entries(value).map(([name, member]) => [name, tagged(member)])) } });
}

function plain({ value }: NestedParamValue): JsonValue {
	if (value.case === "mapLiteral") return Object.fromEntries(Object.entries(value.value.map).map(([name, member]) => [name, plain(member)]));
	if (value.case === "listLiteral") return value.value.values.map(plain);
	if (value.case === undefined) return null;
	// A literal's JSON has one member, such as {"stringValue": "FILE"}.
	return Object.values(toJson(ParamValueSchema, value.value) as JsonObject)[0] ?? null;
}

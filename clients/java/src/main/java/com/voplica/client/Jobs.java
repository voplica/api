package com.voplica.client;

import com.google.protobuf.InvalidProtocolBufferException;
import com.google.protobuf.ListValue;
import com.google.protobuf.Message;
import com.google.protobuf.NullValue;
import com.google.protobuf.Struct;
import com.google.protobuf.Value;
import com.google.protobuf.util.JsonFormat;
import com.voplica.types.base.NestedListParamValue;
import com.voplica.types.base.NestedMapParamValue;
import com.voplica.types.base.NestedParamValue;
import com.voplica.types.base.NestedParamValue.ValueCase;
import com.voplica.types.base.ParamValue;
import java.util.Map;

/**
 * Typed jobs for the runs of the Voplica API. A run takes its inputs ({@code ExecuteWorkflowRequest.workflow_input}) and
 * answers its outputs ({@code GetWorkflowExecutionResponse.workflow_output}) as values that fit every workflow. These two
 * methods turn a typed message into such a value, and a value into its typed message.
 */
public final class Jobs {
    private Jobs() {
    }

    /**
     * A typed message, such as {@code BaseVideoGenerationInput}, as one input of a run. It is right for every input of
     * every workflow.
     */
    public static NestedParamValue toWorkflowInput(Message message) {
        Struct.Builder fields = Struct.newBuilder();
        try {
            JsonFormat.parser().merge(JsonFormat.printer().preservingProtoFieldNames().print(message), fields);
        } catch (InvalidProtocolBufferException e) {
            throw new IllegalArgumentException(message.getDescriptorForType().getFullName() + " cannot be sent as an input", e);
        }
        return tagged(Value.newBuilder().setStructValue(fields).build());
    }

    /**
     * One output of a run as its typed message. Fields that this version of the package does not know are skipped.
     *
     * @param value the output, such as {@code run.getWorkflowOutputMap().get("data")}
     * @param type  an instance of the type to read, such as {@code BaseVideoGenerationOutput.getDefaultInstance()}
     * @throws IllegalArgumentException       when there is no output: a run has its outputs once its status is COMPLETED
     * @throws InvalidProtocolBufferException when the output is of another type
     */
    @SuppressWarnings("unchecked") // the builder of a T builds a T
    public static <T extends Message> T fromWorkflowOutput(NestedParamValue value, T type) throws InvalidProtocolBufferException {
        if (value == null || value.getValueCase() == ValueCase.VALUE_NOT_SET) {
            throw new IllegalArgumentException("no output to read as " + type.getDescriptorForType().getFullName()
                    + ": a run has its outputs once its status is COMPLETED");
        }
        Message.Builder output = type.newBuilderForType();
        JsonFormat.parser().ignoringUnknownFields().merge(JsonFormat.printer().print(plain(value)), output);
        return (T) output.build();
    }

    private static NestedParamValue tagged(Value value) {
        NestedParamValue.Builder nested = NestedParamValue.newBuilder();
        switch (value.getKindCase()) {
            case STRUCT_VALUE -> {
                NestedMapParamValue.Builder map = NestedMapParamValue.newBuilder();
                value.getStructValue().getFieldsMap().forEach((name, member) -> map.putMap(name, tagged(member)));
                nested.setMapLiteral(map);
            }
            case LIST_VALUE -> {
                NestedListParamValue.Builder list = NestedListParamValue.newBuilder();
                value.getListValue().getValuesList().forEach(member -> list.addValues(tagged(member)));
                nested.setListLiteral(list);
            }
            case STRING_VALUE -> nested.setLiteral(ParamValue.newBuilder().setStringValue(value.getStringValue()));
            case BOOL_VALUE -> nested.setLiteral(ParamValue.newBuilder().setBoolValue(value.getBoolValue()));
            case NUMBER_VALUE -> {
                double number = value.getNumberValue();
                nested.setLiteral(number == (int) number
                        ? ParamValue.newBuilder().setInt32Value((int) number)
                        : ParamValue.newBuilder().setDoubleValue(number));
            }
            default -> nested.setLiteral(ParamValue.newBuilder().setNullValue(NullValue.NULL_VALUE));
        }
        return nested.build();
    }

    private static Value plain(NestedParamValue value) throws InvalidProtocolBufferException {
        if (value.hasMapLiteral()) {
            Struct.Builder fields = Struct.newBuilder();
            for (Map.Entry<String, NestedParamValue> member : value.getMapLiteral().getMapMap().entrySet()) {
                fields.putFields(member.getKey(), plain(member.getValue()));
            }
            return Value.newBuilder().setStructValue(fields).build();
        }
        if (value.hasListLiteral()) {
            ListValue.Builder list = ListValue.newBuilder();
            for (NestedParamValue member : value.getListLiteral().getValuesList()) {
                list.addValues(plain(member));
            }
            return Value.newBuilder().setListValue(list).build();
        }
        // A literal's JSON has one member, such as {"stringValue": "FILE"}.
        Struct.Builder literal = Struct.newBuilder();
        JsonFormat.parser().merge(JsonFormat.printer().print(value.getLiteral()), literal);
        return literal.getFieldsMap().values().stream().findFirst()
                .orElse(Value.newBuilder().setNullValue(NullValue.NULL_VALUE).build());
    }
}

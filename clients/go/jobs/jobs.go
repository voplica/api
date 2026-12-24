// Package jobs carries typed jobs into the runs of the Voplica API and out of them.
//
// A run takes its inputs (ExecuteWorkflowRequest.workflow_input) and answers its outputs
// (GetWorkflowExecutionResponse.workflow_output) as values that fit every workflow. ToWorkflowInput turns a typed message
// into such a value, and FromWorkflowOutput reads a value into its typed message.
package jobs

import (
	"encoding/json"
	"fmt"
	"math"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/voplica/api/clients/go/gen/voplica/types/base"
)

// ToWorkflowInput is a typed message, such as *video.BaseVideoGenerationInput, as one input of a run. It is right for
// every input of every workflow.
func ToWorkflowInput(message proto.Message) (*base.NestedParamValue, error) {
	text, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(message)
	if err != nil {
		return nil, err
	}
	var value any
	if err := json.Unmarshal(text, &value); err != nil {
		return nil, err
	}
	return tagged(value), nil
}

// FromWorkflowOutput reads one output of a run into its typed message, such as *video.BaseVideoGenerationOutput. Fields
// that this version of the definitions does not know are skipped. An output that is not there is an error: a run has its
// outputs once its status is COMPLETED.
func FromWorkflowOutput(value *base.NestedParamValue, message proto.Message) error {
	if value.GetValue() == nil {
		return fmt.Errorf("no output to read as %s: a run has its outputs once its status is COMPLETED", message.ProtoReflect().Descriptor().FullName())
	}
	fields, err := plain(value)
	if err != nil {
		return err
	}
	text, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(text, message)
}

func literal(value *base.ParamValue) *base.NestedParamValue {
	return &base.NestedParamValue{Value: &base.NestedParamValue_Literal{Literal: value}}
}

func tagged(value any) *base.NestedParamValue {
	switch value := value.(type) {
	case string:
		return literal(&base.ParamValue{Value: &base.ParamValue_StringValue{StringValue: value}})
	case bool:
		return literal(&base.ParamValue{Value: &base.ParamValue_BoolValue{BoolValue: value}})
	case float64:
		if value == math.Trunc(value) && math.Abs(value) <= math.MaxInt32 {
			return literal(&base.ParamValue{Value: &base.ParamValue_Int32Value{Int32Value: int32(value)}})
		}
		return literal(&base.ParamValue{Value: &base.ParamValue_DoubleValue{DoubleValue: value}})
	case []any:
		list := &base.NestedListParamValue{}
		for _, member := range value {
			list.Values = append(list.Values, tagged(member))
		}
		return &base.NestedParamValue{Value: &base.NestedParamValue_ListLiteral{ListLiteral: list}}
	case map[string]any:
		fields := make(map[string]*base.NestedParamValue, len(value))
		for name, member := range value {
			fields[name] = tagged(member)
		}
		return &base.NestedParamValue{Value: &base.NestedParamValue_MapLiteral{MapLiteral: &base.NestedMapParamValue{Map: fields}}}
	}
	return literal(&base.ParamValue{Value: &base.ParamValue_NullValue{}})
}

func plain(value *base.NestedParamValue) (any, error) {
	switch value := value.GetValue().(type) {
	case *base.NestedParamValue_MapLiteral:
		fields := make(map[string]any, len(value.MapLiteral.GetMap()))
		for name, member := range value.MapLiteral.GetMap() {
			field, err := plain(member)
			if err != nil {
				return nil, err
			}
			fields[name] = field
		}
		return fields, nil
	case *base.NestedParamValue_ListLiteral:
		list := make([]any, 0, len(value.ListLiteral.GetValues()))
		for _, member := range value.ListLiteral.GetValues() {
			each, err := plain(member)
			if err != nil {
				return nil, err
			}
			list = append(list, each)
		}
		return list, nil
	}
	// A literal's JSON has one member, such as {"stringValue": "FILE"}.
	text, err := protojson.Marshal(value.GetLiteral())
	if err != nil {
		return nil, err
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(text, &members); err != nil {
		return nil, err
	}
	for _, member := range members {
		return member, nil
	}
	return nil, nil
}

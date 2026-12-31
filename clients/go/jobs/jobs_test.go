package jobs

import (
	"encoding/json"
	"os"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/voplica/api/clients/go/gen/voplica/api/workflow"
	_ "github.com/voplica/api/clients/go/gen/voplica/types/ai/audio"
	_ "github.com/voplica/api/clients/go/gen/voplica/types/ai/image"
	"github.com/voplica/api/clients/go/gen/voplica/types/ai/video"
	"github.com/voplica/api/clients/go/gen/voplica/types/base"
	_ "github.com/voplica/api/clients/go/gen/voplica/types/image"
)

// job is a case of clients/testdata/jobs.json, the same for every client's helper.
type job struct {
	Name    string
	Type    string
	Message json.RawMessage
	Value   json.RawMessage
}

func jobs(t *testing.T) (requests, answers, refused []job) {
	t.Helper()
	data, err := os.ReadFile("../../testdata/jobs.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Requests, Answers, Refused []job }
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Requests) != 9 || len(file.Answers) != 4 || len(file.Refused) != 7 {
		t.Fatalf("jobs.json holds %d requests, %d answers and %d refused, not 9, 4 and 7", len(file.Requests), len(file.Answers), len(file.Refused))
	}
	return file.Requests, file.Answers, file.Refused
}

// read parses JSON into a message, and stops the test when it is refused.
func read[M proto.Message](t *testing.T, text []byte, message M) M {
	t.Helper()
	if err := protojson.Unmarshal(text, message); err != nil {
		t.Fatal(err)
	}
	return message
}

// typed is an empty message of the case's type.
func (j job) typed(t *testing.T) proto.Message {
	t.Helper()
	kind, err := protoregistry.GlobalTypes.FindMessageByName(protoreflect.FullName(j.Type))
	if err != nil {
		t.Fatal(err)
	}
	return kind.New().Interface()
}

func TestATypedMessageBecomesTheValueThatARunTakesAndReadsBackEqual(t *testing.T) {
	requests, _, _ := jobs(t)
	for _, each := range requests {
		t.Run(each.Name, func(t *testing.T) {
			message := read(t, each.Message, each.typed(t))
			value, err := ToWorkflowInput(message)
			if err != nil {
				t.Fatal(err)
			}
			if want := read(t, each.Value, &base.NestedParamValue{}); !proto.Equal(value, want) {
				t.Errorf("the value is\n%v, not\n%v", value, want)
			}
			back := each.typed(t)
			if err := FromWorkflowOutput(value, back); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(back, message) {
				t.Errorf("the message comes back as\n%v, not\n%v", back, message)
			}
		})
	}
}

func TestAnOutputBecomesItsTypedMessageAndWhatThisVersionDoesNotKnowIsSkipped(t *testing.T) {
	_, answers, _ := jobs(t)
	for _, each := range answers {
		t.Run(each.Name, func(t *testing.T) {
			output := each.typed(t)
			if err := FromWorkflowOutput(read(t, each.Value, &base.NestedParamValue{}), output); err != nil {
				t.Fatal(err)
			}
			if want := read(t, each.Message, each.typed(t)); !proto.Equal(output, want) {
				t.Errorf("the output is\n%v, not\n%v", output, want)
			}
		})
	}
	output := &video.BaseVideoGenerationOutput{}
	if err := FromWorkflowOutput(read(t, answers[0].Value, &base.NestedParamValue{}), output); err != nil {
		t.Fatal(err)
	}
	if id := output.GetInferenceOutput().GetVideo().GetId(); id != "FILE" {
		t.Errorf("the video's file is %q", id)
	}
}

func TestAnOutputThatIsNotThereIsAnErrorAndNeverAnEmptyMessage(t *testing.T) {
	const want = "no output to read as voplica.types.ai.video.BaseVideoGenerationOutput: a run has its outputs once its status is COMPLETED"
	running := &workflow.GetWorkflowExecutionResponse{}
	for name, value := range map[string]*base.NestedParamValue{"no output": running.GetWorkflowOutput()["data"], "no value": {}} {
		if err := FromWorkflowOutput(value, &video.BaseVideoGenerationOutput{}); err == nil || err.Error() != want {
			t.Errorf("%s: the error is %v", name, err)
		}
	}
}

func TestAValueThatIsNoMessageIsAnErrorAndNeverAnEmptyMessage(t *testing.T) {
	_, _, refused := jobs(t)
	for _, each := range refused {
		value := read(t, each.Value, &base.NestedParamValue{})
		if err := FromWorkflowOutput(value, each.typed(t)); err == nil {
			t.Errorf("%s: no error", each.Name)
		}
	}
}

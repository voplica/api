// Command video makes a video with the generated Go types: it starts a run with a typed request, waits for it and reads
// the answer into its type. It costs credits. Generate the packages first (at the repository root,
// `buf generate --template clients/go/buf.gen.yaml`), then run it in clients/go, with your API key in VOPLICA_API_KEY:
//
//	go run ./example/video
package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/voplica/api/clients/go/gen/voplica/api/workflow"
	"github.com/voplica/api/clients/go/gen/voplica/types/ai/video"
	"github.com/voplica/api/clients/go/gen/voplica/types/base"
	"github.com/voplica/api/clients/go/jobs"
)

const (
	api  = "https://api.voplica.com"
	runs = "voplica.api.workflow.WorkflowExecutionService/"
)

// wait is the time between two looks at a run.
var wait = 5 * time.Second

// call sends request to method ("<package>.<Service>/<Method>") as JSON and reads the answer into response.
func call(method string, request, response proto.Message) error {
	body, err := protojson.Marshal(request)
	if err != nil {
		return err
	}
	httpRequest, err := http.NewRequest(http.MethodPost, api+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Authorization", "Bearer "+os.Getenv("VOPLICA_API_KEY"))
	answer, err := http.DefaultClient.Do(httpRequest)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	data, err := io.ReadAll(answer.Body)
	if err != nil {
		return err
	}
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", answer.Status, data)
	}
	return protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(data, response)
}

// makeVideo starts a run that makes a video, waits for its end and returns its answer.
func makeVideo(request *video.BaseVideoGenerationInput) (*video.BaseVideoGenerationOutput, error) {
	found := &workflow.GetWorkflowVariantResponse{}
	key := &workflow.GetWorkflowVariantRequest_IdempotencyKey{IdempotencyKey: "workflow.video.gen.enriched.v1"}
	if err := call("voplica.api.workflow.WorkflowVariantService/GetWorkflowVariant", &workflow.GetWorkflowVariantRequest{Attribute: key}, found); err != nil {
		return nil, err
	}
	input, err := jobs.ToWorkflowInput(request)
	if err != nil {
		return nil, err
	}
	started := &workflow.ExecuteWorkflowResponse{}
	if err := call(runs+"ExecuteWorkflow", &workflow.ExecuteWorkflowRequest{
		WorkflowVariantId: found.GetWorkflowVariant().GetVariantId(),
		Visibility:        base.VisibilityType_PRIVATE,
		WorkflowInput:     map[string]*base.NestedParamValue{"main": input},
	}, started); err != nil {
		return nil, err
	}
	// Each call answers when the run has ended, and after 60 seconds at the latest.
	look := &workflow.GetWorkflowExecutionRequest{WorkflowExecutionId: started.GetWorkflowExecutionId(), WaitSeconds: 60}
	for {
		run := &workflow.GetWorkflowExecutionResponse{}
		if err := call(runs+"GetWorkflowExecution", look, run); err != nil {
			return nil, err
		}
		switch status := run.GetWorkflowExecution().GetStatus(); status {
		case base.JobStatus_COMPLETED:
			output := &video.BaseVideoGenerationOutput{}
			return output, jobs.FromWorkflowOutput(run.GetWorkflowOutput()["data"], output)
		case base.JobStatus_FAILED, base.JobStatus_CANCELLED:
			return nil, fmt.Errorf("the run ended as %v: %v", status, run.GetMessages())
		}
		time.Sleep(wait)
	}
}

func main() {
	output, err := makeVideo(&video.BaseVideoGenerationInput{
		Prompt:    proto.String("A paper boat drifts on a calm pond at dawn."),
		NumFrames: proto.Uint32(243), // 10 seconds
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("The video's file:", output.GetInferenceOutput().GetVideo().GetId())
	for _, warning := range output.GetWarnings() {
		fmt.Println(warning.GetCode(), warning.GetMessage())
	}
}

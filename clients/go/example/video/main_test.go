package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/voplica/api/clients/go/gen/voplica/api/workflow"
	"github.com/voplica/api/clients/go/gen/voplica/types/ai/video"
	"github.com/voplica/api/clients/go/jobs"
)

// answers makes the HTTP client answer the test's requests with these bodies, in turn; it returns the requests' methods and
// bodies. Nothing leaves the machine.
func answers(t *testing.T, bodies ...string) *[][2]string {
	t.Helper()
	sent := &[][2]string{}
	http.DefaultClient.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		*sent = append(*sent, [2]string{r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:], string(data)})
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(bodies[len(*sent)-1])), Request: r}, nil
	})
	waited := wait
	wait = time.Millisecond
	t.Cleanup(func() { http.DefaultClient.Transport, wait = nil, waited })
	return sent
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTheExampleStartsATypedRunAndReadsItsTypedAnswer(t *testing.T) {
	data, err := os.ReadFile("../../../testdata/jobs.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Answers []struct{ Value json.RawMessage }
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	sent := answers(t, `{"workflowVariant": {"variantId": "VARIANT"}}`, `{"workflowExecutionId": "RUN"}`, `{"workflowExecution": {"status": "RUNNING"}}`,
		`{"workflowExecution": {"status": "COMPLETED"}, "workflowOutput": {"data": `+string(file.Answers[0].Value)+`}}`)
	request := &video.BaseVideoGenerationInput{Prompt: proto.String("A paper boat."), NumFrames: proto.Uint32(243)}

	output, err := makeVideo(request)

	if err != nil {
		t.Fatal(err)
	}
	if id := output.GetInferenceOutput().GetVideo().GetId(); id != "FILE" {
		t.Errorf("the video's file is %q", id)
	}
	var methods []string
	for _, each := range *sent {
		methods = append(methods, each[0])
	}
	if got, want := strings.Join(methods, " "), "GetWorkflowVariant ExecuteWorkflow GetWorkflowExecution GetWorkflowExecution"; got != want {
		t.Fatalf("the calls are %s, not %s", got, want)
	}
	for _, each := range (*sent)[2:] {
		look := &workflow.GetWorkflowExecutionRequest{}
		if err := protojson.Unmarshal([]byte(each[1]), look); err != nil || look.GetWorkflowExecutionId() != "RUN" || look.GetWaitSeconds() != 60 {
			t.Errorf("the run is read with %s (%v)", each[1], err)
		}
	}
	started, arrived := &workflow.ExecuteWorkflowRequest{}, &video.BaseVideoGenerationInput{}
	if err := protojson.Unmarshal([]byte((*sent)[1][1]), started); err != nil {
		t.Fatal(err)
	}
	if err := jobs.FromWorkflowOutput(started.GetWorkflowInput()["main"], arrived); err != nil {
		t.Fatal(err)
	}
	if started.GetWorkflowVariantId() != "VARIANT" || !proto.Equal(arrived, request) {
		t.Errorf("the run is started with %v", started)
	}
}

func TestARunThatFailsIsAnErrorWithItsMessages(t *testing.T) {
	answers(t, `{"workflowVariant": {"variantId": "VARIANT"}}`, `{"workflowExecutionId": "RUN"}`,
		`{"workflowExecution": {"status": "FAILED"}, "messages": [{"message": "The prompt is too long."}]}`)

	_, err := makeVideo(&video.BaseVideoGenerationInput{})

	if err == nil || !strings.Contains(err.Error(), "the run ended as FAILED") || !strings.Contains(err.Error(), "The prompt is too long.") {
		t.Errorf("the error is %v", err)
	}
}

// A run that somebody stops is CANCELLING first, which is no end: the example goes on asking.
func TestAStoppedRunIsAskedForUntilItHasEnded(t *testing.T) {
	sent := answers(t, `{"workflowVariant": {"variantId": "VARIANT"}}`, `{"workflowExecutionId": "RUN"}`, `{"workflowExecution": {"status": "PENDING"}}`,
		`{"workflowExecution": {"status": "CANCELLING"}}`, `{"workflowExecution": {"status": "CANCELLED"}}`)

	_, err := makeVideo(&video.BaseVideoGenerationInput{})

	if err == nil || !strings.Contains(err.Error(), "the run ended as CANCELLED") || len(*sent) != 5 {
		t.Errorf("after %d calls the error is %v", len(*sent), err)
	}
}

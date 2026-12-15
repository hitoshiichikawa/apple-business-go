package devices_test

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hitoshiichikawa/apple-business-go/applebusiness"
	"github.com/hitoshiichikawa/apple-business-go/devices"
)

// Put a device in Lost Mode, wait for it to respond, and check the result on
// the device (Apple Business API 2.9+). The command acts on a real device:
// restrict who can run it. This example has no Output comment, so go test
// compiles it but does not run it.
func ExampleService_ExecuteMdmCommand() {
	var c *applebusiness.Client // in practice, create this with applebusiness.NewClient
	svc := devices.New(c)

	exec, err := svc.ExecuteMdmCommand(context.Background(), devices.ExecuteMdmCommandInput{
		CommandType:   devices.MdmCommandEnableLostMode,
		SerialNumbers: []string{"DNQG1234ABCD"},
		Params: &devices.MdmCommandParams{
			Message:     "This device was lost. Please call the number below.",
			PhoneNumber: "1-800-555-0199",
		},
	})
	if err != nil {
		// On a 5xx or network error the command may still have been accepted.
		// Check the device with MdmDeviceDetails before sending it again.
		return
	}
	if exec.Attributes.DevicesAccepted == 0 {
		return // nothing to wait for
	}

	// An online device responds within seconds, but an offline one does not
	// respond until it connects, so always set a deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	exec, err = svc.PollMdmCommandExecution(ctx, exec.ID, 0)
	if err != nil && exec == nil {
		return
	}
	for _, d := range exec.Attributes.PerDeviceStatus {
		if strings.EqualFold(d.Status, devices.MdmCommandDeviceStatusAcknowledged) {
			fmt.Println(d.SerialNumber, "is in Lost Mode")
			continue
		}
		for _, e := range d.ErrorChain {
			fmt.Println(d.SerialNumber, d.Status, e.ErrorCode, e.LocalizedDescription)
		}
	}
}

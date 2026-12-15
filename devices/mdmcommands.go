package devices

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/hitoshiichikawa/apple-business-go/applebusiness"
)

// デバイス管理コマンド（Apple Business API 2.9、2026-12-08 追加）。
// POST /v1/mdmCommandExecutions で実行し、GET /v1/mdmCommandExecutions/{id} で状態を取得する。
// 仕様の出所と確定しなかった点は docs/specs/68-api-2-9-mdm-commands/design.md を参照。

// ErrInvalidMdmCommand reports an ExecuteMdmCommandInput that violates a
// constraint documented by Apple. No request is sent when it is returned.
// The error message names the violated constraint, never a parameter value.
var ErrInvalidMdmCommand = errors.New("devices: invalid MDM command")

// MaxMdmCommandTargets is the maximum number of serial numbers per command
// execution (Apple documents "a max limit of 100 serial numbers").
const MaxMdmCommandTargets = 100

// Device management command types (MdmCommandType, API 2.9+). Each command acts
// on real devices. Apple rejects other commands with error 12078 while a device
// is in Lost Mode, until Lost Mode is disabled.
const (
	// MdmCommandDeviceLock locks a Mac or Apple Vision Pro, optionally showing
	// MdmCommandParams.Message and PhoneNumber. Apple: not available for devices
	// with the BYOD enrollment type, while a lock is pending, or when the device
	// is already locked. Apple does not document how the unlock PIN is handled;
	// MdmCommandParams has no PIN field.
	MdmCommandDeviceLock = "DEVICE_LOCK"

	// MdmCommandEraseDevice erases all content and settings on the device.
	// Irreversible: the data cannot be recovered through the API. Apple: not
	// available for devices with the BYOD enrollment type, or while an erase is
	// pending. Apple does not document the defaults of
	// MdmCommandParams.PreserveDataPlan and DisallowProximitySetup; set both
	// explicitly.
	//
	// In a real tenant the erased device never reported a response: its
	// status stayed MdmCommandDeviceStatusPending (for 40 minutes, also after
	// it was erased and enrolled again), so PollMdmCommandExecution waits
	// until ctx ends. Check the device instead. MdmDeviceDetails returned a
	// 404 within a second of the command being accepted, and returned the
	// device again after it enrolled again, with a LastEnrollment later than
	// before sending. DeviceEraseStatus was NOT_ERASED before and after.
	// Enrolling again needs someone to go through Setup Assistant on the
	// device, and once the device waited in Apple Business for an
	// administrator to approve it; the details stayed 404 until then.
	MdmCommandEraseDevice = "ERASE_DEVICE"

	// MdmCommandClearPasscode removes the passcode from a supervised iPhone or
	// iPad, leaving the device unprotected until a new passcode is set. Apple:
	// the device needs a passcode and an escrowed unlock token, and can't be in
	// Lost Mode; not available for devices with the BYOD enrollment type.
	MdmCommandClearPasscode = "CLEAR_PASSCODE"

	// MdmCommandSetRecoveryLock sets or changes the Recovery Lock password on a
	// Mac with Apple silicon (MdmCommandParams.NewPassword, and CurrentPassword
	// if one is already set). Losing the password can block recovery of the Mac.
	MdmCommandSetRecoveryLock = "SET_RECOVERY_LOCK"

	// MdmCommandRotateFileVaultKey rotates the FileVault recovery key on a Mac
	// (MdmCommandParams.KeyType). Apple does not list the KeyType values.
	MdmCommandRotateFileVaultKey = "ROTATE_FILE_VAULT_KEY"

	// MdmCommandSetFirmwarePassword sets or changes the firmware password on an
	// Intel-based Mac (MdmCommandParams.NewPassword / CurrentPassword /
	// Password). Losing the password can block recovery of the Mac.
	MdmCommandSetFirmwarePassword = "SET_FIRMWARE_PASSWORD"

	// MdmCommandEnableLostMode puts a supervised iPhone or iPad in Lost Mode,
	// showing MdmCommandParams.Message, PhoneNumber and Footnote on the Lock
	// Screen. Apple requires Message, PhoneNumber, or both (ExecuteMdmCommand
	// checks this before sending); not available for devices with the BYOD
	// enrollment type. While in Lost Mode the device rejects other commands
	// with error 12078 until MdmCommandDisableLostMode is sent.
	MdmCommandEnableLostMode = "ENABLE_LOST_MODE"

	// MdmCommandDisableLostMode takes an iPhone or iPad out of Lost Mode.
	// Apple: not available for devices with the BYOD enrollment type.
	MdmCommandDisableLostMode = "DISABLE_LOST_MODE"

	// MdmCommandPlayLostModeSound plays a sound on an iPhone or iPad that is in
	// Lost Mode. Apple: not available for devices with the BYOD enrollment type.
	MdmCommandPlayLostModeSound = "PLAY_LOST_MODE_SOUND"
)

// MdmCommandChannelDevice is the device channel. It is the only channel value
// shown in Apple's documentation, and ExecuteMdmCommand sends it when
// ExecuteMdmCommandInput.Channel is empty. In a real tenant the response to
// ExecuteMdmCommand echoed "DEVICE", while GetMdmCommandExecution returned
// "device" in lower case; compare Channel with strings.EqualFold.
const MdmCommandChannelDevice = "DEVICE"

// Per-device command status values (MdmPerDeviceStatus.Status). Apple does not
// list the possible values, so others may appear; compare with
// strings.EqualFold.
//
// Apple's documentation example shows "Acknowledged" and "Error", but a real
// tenant returned "ACKNOWLEDGED" for devices that acknowledged a command and
// "PENDING" for a device that had not responded. "ERROR" has not been
// observed and assumes the same upper-case form.
const (
	MdmCommandDeviceStatusAcknowledged = "ACKNOWLEDGED"
	MdmCommandDeviceStatusPending      = "PENDING"
	MdmCommandDeviceStatusError        = "ERROR"
)

// ExecuteMdmCommandInput is the input of ExecuteMdmCommand.
type ExecuteMdmCommandInput struct {
	// CommandType is required: one of the MdmCommand* constants. Other values
	// are sent unchanged, so command types Apple adds later can be used.
	CommandType string
	// Channel is optional and defaults to MdmCommandChannelDevice.
	Channel string
	// SerialNumbers is required: 1 to MaxMdmCommandTargets non-empty serial
	// numbers of devices enrolled in Apple's built-in device management service.
	SerialNumbers []string
	// Params is optional: the command-specific parameters.
	Params *MdmCommandParams
}

// MdmCommandParams holds command-specific parameters (MdmCommandParams).
// Which fields apply depends on the command type; ExecuteMdmCommand does not
// check the combination except for MdmCommandEnableLostMode.
//
// The password fields are only sent: the API does not return them, so keeping
// them is the caller's responsibility. Do not log an input that holds them
// (for example with %+v).
type MdmCommandParams struct {
	// Message is shown on the device Lock Screen (DEVICE_LOCK, ENABLE_LOST_MODE).
	Message string `json:"message,omitempty"`
	// PhoneNumber is shown on the device Lock Screen (DEVICE_LOCK, ENABLE_LOST_MODE).
	PhoneNumber string `json:"phoneNumber,omitempty"`
	// Footnote is shown on the device Lock Screen (ENABLE_LOST_MODE).
	Footnote string `json:"footnote,omitempty"`
	// NewPassword is the new password to set (SET_RECOVERY_LOCK,
	// SET_FIRMWARE_PASSWORD). The API never returns it; store it yourself.
	NewPassword string `json:"newPassword,omitempty"`
	// CurrentPassword is the current password, if one is already set
	// (SET_RECOVERY_LOCK, SET_FIRMWARE_PASSWORD). The API never returns it.
	CurrentPassword string `json:"currentPassword,omitempty"`
	// Password is "a password value" for SET_FIRMWARE_PASSWORD; Apple does not
	// document how it differs from NewPassword. The API never returns it.
	Password string `json:"password,omitempty"`
	// PreserveDataPlan is whether to preserve the cellular data plan when
	// erasing the device (ERASE_DEVICE). Apple does not document the default.
	PreserveDataPlan *bool `json:"preserveDataPlan,omitempty"`
	// DisallowProximitySetup is whether to prevent the erased device from using
	// proximity setup (ERASE_DEVICE). Apple does not document the default.
	DisallowProximitySetup *bool `json:"disallowProximitySetup,omitempty"`
	// KeyType is the type of FileVault key to rotate (ROTATE_FILE_VAULT_KEY).
	// Apple does not list the values.
	KeyType string `json:"keyType,omitempty"`
}

// MdmCommandExecution is a device management command execution
// (resource type "mdmCommandExecutions"). Its ID is the execution ID.
type MdmCommandExecution = applebusiness.ResourceObject[MdmCommandExecutionAttributes]

// MdmCommandExecutionAttributes holds the attributes of an MdmCommandExecution.
// Apple marks none of them as required and describes none of them.
type MdmCommandExecutionAttributes struct {
	CommandType string `json:"commandType,omitempty"`
	Channel     string `json:"channel,omitempty"`
	// DevicesAccepted and DevicesRejected are in the response to
	// ExecuteMdmCommand. Apple's example of GetMdmCommandExecution omits them,
	// and a real tenant returned null there, which decodes as zero.
	DevicesAccepted int `json:"devicesAccepted,omitempty"`
	DevicesRejected int `json:"devicesRejected,omitempty"`
	// Error is undocumented. PollMdmCommandExecution stops when it is non-empty.
	Error           string `json:"error,omitempty"`
	CreatedDateTime string `json:"createdDateTime,omitempty"`
	// StatusSummary is nil when the response has no statusSummary, which is
	// distinct from a summary whose counts are all zero. In a real tenant the
	// response to ExecuteMdmCommand had neither StatusSummary nor
	// CreatedDateTime; get the execution for them.
	StatusSummary   *MdmCommandStatusSummary `json:"statusSummary,omitempty"`
	PerDeviceStatus []MdmPerDeviceStatus     `json:"perDeviceStatus,omitempty"`
}

// MdmCommandStatusSummary counts the targeted devices by their response.
type MdmCommandStatusSummary struct {
	Total        int `json:"total"`        // devices targeted by the command
	Pending      int `json:"pending"`      // devices that have not yet responded
	Acknowledged int `json:"acknowledged"` // devices that acknowledged the command
	Error        int `json:"error"`        // devices that reported an error
}

// MdmPerDeviceStatus is the status of a command on one device.
type MdmPerDeviceStatus struct {
	SerialNumber string `json:"serialNumber,omitempty"`
	// Status is a per-device status such as MdmCommandDeviceStatusAcknowledged
	// or MdmCommandDeviceStatusError. Apple does not list the possible values,
	// and its example differs in case from real responses; compare with
	// strings.EqualFold.
	Status              string `json:"status,omitempty"`
	RespondedAtDateTime string `json:"respondedAtDateTime,omitempty"`
	// ErrorChain describes the failure if the command failed on the device.
	ErrorChain []MdmErrorChainItem `json:"errorChain,omitempty"`
}

// MdmErrorChainItem is one entry of a per-device error chain.
type MdmErrorChainItem struct {
	LocalizedDescription string `json:"localizedDescription,omitempty"`
	ErrorCode            int    `json:"errorCode,omitempty"`   // e.g. 12064
	ErrorDomain          string `json:"errorDomain,omitempty"` // e.g. "MCMDMErrorDomain"
}

// validateMdmCommandInput checks the constraints Apple documents, so that an
// invalid command never reaches the API. The message names the constraint and
// an index or count, never a parameter value (passwords included).
// Duplicate serial numbers and the combination of command type and parameters
// are not checked: Apple documents neither, so the API decides.
func validateMdmCommandInput(in ExecuteMdmCommandInput) error {
	switch {
	case in.CommandType == "":
		return fmt.Errorf("%w: commandType is required", ErrInvalidMdmCommand)
	case len(in.SerialNumbers) == 0:
		return fmt.Errorf("%w: at least one serial number is required", ErrInvalidMdmCommand)
	case len(in.SerialNumbers) > MaxMdmCommandTargets:
		return fmt.Errorf("%w: %d serial numbers exceed the limit of %d",
			ErrInvalidMdmCommand, len(in.SerialNumbers), MaxMdmCommandTargets)
	}
	for i, sn := range in.SerialNumbers {
		if sn == "" {
			return fmt.Errorf("%w: serial number at index %d is empty", ErrInvalidMdmCommand, i)
		}
	}
	if in.CommandType == MdmCommandEnableLostMode &&
		(in.Params == nil || (in.Params.Message == "" && in.Params.PhoneNumber == "")) {
		return fmt.Errorf("%w: %s requires message or phoneNumber", ErrInvalidMdmCommand, MdmCommandEnableLostMode)
	}
	return nil
}

// mdmCommandExecutionCreate is the request body of POST /v1/mdmCommandExecutions
// (MdmCommandExecutionCreateRequest).
type mdmCommandExecutionCreate struct {
	Data struct {
		Type       string `json:"type"`
		Attributes struct {
			CommandType  string             `json:"commandType"`
			Channel      string             `json:"channel"`
			Targets      []mdmCommandTarget `json:"targets"`
			CommandParam *MdmCommandParams  `json:"commandParam,omitempty"`
		} `json:"attributes"`
	} `json:"data"`
}

// mdmCommandTarget is one entry of targets (MdmCommandTarget).
type mdmCommandTarget struct {
	SerialNumber string `json:"serialNumber"`
}

// ExecuteMdmCommand sends a device management command to the devices with the
// given serial numbers (POST /v1/mdmCommandExecutions, API 2.9+) and returns
// the execution: its ID, DevicesAccepted and DevicesRejected. Wait for the
// devices' responses with PollMdmCommandExecution.
//
// When every target is rejected (for example, a serial number that is not in
// the organization), a real tenant answered with a success response that had
// DevicesAccepted 0, DevicesRejected 1 and an empty ID, not an error. Check
// DevicesAccepted, or that the ID is not empty, before waiting.
//
// The command acts on real devices, and some commands cannot be undone:
// MdmCommandEraseDevice erases all content and settings. Restrict who can call
// this in your application and keep an audit log.
//
// The input is checked against the constraints Apple documents before
// sending; a violation returns an error wrapping ErrInvalidMdmCommand and
// sends nothing. A 429 is retried (the API did not process the request). A 5xx
// or a network error is returned without retrying, because the command may
// already have been accepted; the API cannot list executions, so before
// sending again, check the devices' state with MdmDeviceDetails (for example
// LostModeStatus; for MdmCommandEraseDevice see its notes). An API error is
// returned as *applebusiness.APIError with its status code and error codes.
func (s *Service) ExecuteMdmCommand(ctx context.Context, in ExecuteMdmCommandInput) (*MdmCommandExecution, error) {
	if err := validateMdmCommandInput(in); err != nil {
		return nil, err
	}
	var body mdmCommandExecutionCreate
	body.Data.Type = "mdmCommandExecutions"
	attrs := &body.Data.Attributes
	attrs.CommandType = in.CommandType
	attrs.Channel = in.Channel
	if attrs.Channel == "" {
		attrs.Channel = MdmCommandChannelDevice
	}
	attrs.Targets = make([]mdmCommandTarget, len(in.SerialNumbers))
	for i, sn := range in.SerialNumbers {
		attrs.Targets[i] = mdmCommandTarget{SerialNumber: sn}
	}
	attrs.CommandParam = in.Params
	return applebusiness.Create[MdmCommandExecutionAttributes](ctx, s.c, "/v1/mdmCommandExecutions", body)
}

// GetMdmCommandExecution returns the current state of a command execution
// (GET /v1/mdmCommandExecutions/{id}, API 2.9+): the summary of the devices'
// responses and the status of each device. A missing execution is a 404
// (applebusiness.IsNotFound).
func (s *Service) GetMdmCommandExecution(ctx context.Context, id string) (*MdmCommandExecution, error) {
	return applebusiness.Get[MdmCommandExecutionAttributes](ctx, s.c, "/v1/mdmCommandExecutions/"+url.PathEscape(id))
}

// mdmCommandPollDefaultInterval is the interval PollMdmCommandExecution uses
// when interval <= 0. It is longer than PollActivity's 3 seconds: an offline
// device does not respond until it connects, and a real tenant answered about
// 13 consecutive reads with 429 (Retry-After: 60). A var so tests can shorten
// it.
var mdmCommandPollDefaultInterval = 10 * time.Second

// mdmCommandExecutionDone reports whether waiting can stop: the execution has
// an error (undocumented by Apple; treated as a failure of the whole
// execution), or every targeted device has responded (statusSummary.pending is
// "the number of devices that have not yet responded"). Without a
// statusSummary the execution is not done.
func mdmCommandExecutionDone(a MdmCommandExecutionAttributes) bool {
	if a.Error != "" {
		return true
	}
	return a.StatusSummary != nil && a.StatusSummary.Pending == 0
}

// PollMdmCommandExecution gets the execution immediately and then every
// interval (10 seconds when interval <= 0) until every targeted device has
// responded (StatusSummary.Pending == 0) or the execution reports an Error.
// Check PerDeviceStatus for each device's result: a device that responded may
// have reported an error.
//
// Give ctx a deadline. In a real tenant an online iPhone responded within
// seconds to the Lost Mode commands and MdmCommandClearPasscode, but an
// offline or powered-off device does not respond until it connects and can
// keep Pending above zero indefinitely. An erased device did not respond at
// all (see MdmCommandEraseDevice). If DevicesAccepted was 0 the ID is empty
// and there is nothing to wait for. When ctx ends, the last execution state
// obtained (nil if none) is returned with ctx.Err(). When a get fails for
// another reason, the last state is returned with that error.
func (s *Service) PollMdmCommandExecution(ctx context.Context, id string, interval time.Duration) (*MdmCommandExecution, error) {
	if interval <= 0 {
		interval = mdmCommandPollDefaultInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var last *MdmCommandExecution
	for {
		exec, err := s.GetMdmCommandExecution(ctx, id)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return last, ctxErr
			}
			return last, err
		}
		last = exec
		if mdmCommandExecutionDone(exec.Attributes) {
			return exec, nil
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-ticker.C:
		}
	}
}

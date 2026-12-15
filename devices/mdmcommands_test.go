package devices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hitoshiichikawa/apple-business-go/applebusiness"
	"github.com/hitoshiichikawa/apple-business-go/internal/testutil"
)

// DocC の例（create-a-mdmcommandexecution / get-mdmcommandexecution-information、2026-12-09 取得）。
const (
	doccExecuteRequest = `{
  "data": {
    "type": "mdmCommandExecutions",
    "attributes": {
      "commandType": "DEVICE_LOCK",
      "channel": "DEVICE",
      "targets": [
        { "serialNumber": "DNQG1234ABCD" },
        { "serialNumber": "FVFX5678EFGH" }
      ],
      "commandParam": {
        "message": "This device has been locked by your administrator.",
        "phoneNumber": "1-800-555-0199"
      }
    }
  }
}`
	doccExecuteResponse = `{
  "data": {
    "type": "mdmCommandExecutions",
    "id": "A3C7E49F18DB4B2FA6D8E91C53720BDE",
    "attributes": {
      "commandType": "DEVICE_LOCK",
      "channel": "DEVICE",
      "devicesAccepted": 2,
      "devicesRejected": 0
    },
    "links": {
      "self": "https://api-business.apple.com/v1/mdmCommandExecutions/A3C7E49F18DB4B2FA6D8E91C53720BDE"
    }
  },
  "links": {
    "self": "https://api-business.apple.com/v1/mdmCommandExecutions/A3C7E49F18DB4B2FA6D8E91C53720BDE"
  }
}`
	doccGetResponse = `{
  "data": {
    "type": "mdmCommandExecutions",
    "id": "A3C7E49F18DB4B2FA6D8E91C53720BDE",
    "attributes": {
      "commandType": "DEVICE_LOCK",
      "channel": "DEVICE",
      "createdDateTime": "2026-09-15T14:30:00Z",
      "statusSummary": {
        "total": 2,
        "pending": 0,
        "acknowledged": 1,
        "error": 1
      },
      "perDeviceStatus": [
        {
          "serialNumber": "DNQG1234ABCD",
          "status": "Acknowledged",
          "respondedAtDateTime": "2026-09-15T14:31:12Z"
        },
        {
          "serialNumber": "FVFX5678EFGH",
          "status": "Error",
          "respondedAtDateTime": "2026-09-15T14:31:45Z",
          "errorChain": [
            {
              "localizedDescription": "The device is not supervised.",
              "errorCode": 12064,
              "errorDomain": "MCMDMErrorDomain"
            }
          ]
        }
      ]
    },
    "links": {
      "self": "https://api-business.apple.com/v1/mdmCommandExecutions/A3C7E49F18DB4B2FA6D8E91C53720BDE"
    }
  },
  "links": {
    "self": "https://api-business.apple.com/v1/mdmCommandExecutions/A3C7E49F18DB4B2FA6D8E91C53720BDE"
  }
}`
)

// recordedRequest は偽の API サーバが受け取ったリクエスト。
type recordedRequest struct {
	Method, EscapedPath string
	Body                []byte
}

// fakeAPI は受け取ったリクエストを記録し、respond の返す応答（status と本文）を返す偽の API サーバ。
type fakeAPI struct {
	mu       sync.Mutex
	requests []recordedRequest
	respond  func(n int, r *http.Request) (int, http.Header, string) // n は 0 始まりの受信回数
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	n := len(f.requests)
	f.requests = append(f.requests, recordedRequest{Method: r.Method, EscapedPath: r.URL.EscapedPath(), Body: body})
	f.mu.Unlock()
	status, header, resp := f.respond(n, r)
	for k, v := range header {
		w.Header()[k] = v
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, resp)
}

func (f *fakeAPI) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakeAPI) request(t *testing.T, i int) recordedRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if i >= len(f.requests) {
		t.Fatalf("request %d not received (got %d)", i, len(f.requests))
	}
	return f.requests[i]
}

// newFakeAPI は常に同じ応答を返す偽の API サーバと、それにつながる Service を返す。
func newFakeAPI(t *testing.T, status int, body string) (*fakeAPI, *Service) {
	t.Helper()
	f := &fakeAPI{respond: func(int, *http.Request) (int, http.Header, string) { return status, nil, body }}
	return f, New(testutil.NewClient(t, f))
}

// jsonValue は JSON をキーの順序や空白に依らず比べられる値にする。
func jsonValue(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("invalid JSON %s: %v", raw, err)
	}
	return v
}

// sentAttributes は送信された本文の data.attributes を返す。
func sentAttributes(t *testing.T, body []byte) map[string]any {
	t.Helper()
	v, _ := jsonValue(t, body).(map[string]any)
	data, _ := v["data"].(map[string]any)
	attrs, ok := data["attributes"].(map[string]any)
	if !ok {
		t.Fatalf("no data.attributes in %s", body)
	}
	return attrs
}

func boolPtr(b bool) *bool { return &b }

// serials は n 件の仮のシリアル（SN000, SN001, ...）を返す。
func serials(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("SN%03d", i)
	}
	return out
}

// ---------------------------------------------------------------------------
// 定数（Req 1.8 / 3.8）

func TestMdmCommandConstants_MatchDocC(t *testing.T) {
	// Arrange: DocC（MdmCommandType / MdmCommandExecutionCreateRequest の例）に書かれた値。
	cases := map[string]struct{ got, want string }{
		"DEVICE_LOCK":           {MdmCommandDeviceLock, "DEVICE_LOCK"},
		"ERASE_DEVICE":          {MdmCommandEraseDevice, "ERASE_DEVICE"},
		"CLEAR_PASSCODE":        {MdmCommandClearPasscode, "CLEAR_PASSCODE"},
		"SET_RECOVERY_LOCK":     {MdmCommandSetRecoveryLock, "SET_RECOVERY_LOCK"},
		"ROTATE_FILE_VAULT_KEY": {MdmCommandRotateFileVaultKey, "ROTATE_FILE_VAULT_KEY"},
		"SET_FIRMWARE_PASSWORD": {MdmCommandSetFirmwarePassword, "SET_FIRMWARE_PASSWORD"},
		"ENABLE_LOST_MODE":      {MdmCommandEnableLostMode, "ENABLE_LOST_MODE"},
		"DISABLE_LOST_MODE":     {MdmCommandDisableLostMode, "DISABLE_LOST_MODE"},
		"PLAY_LOST_MODE_SOUND":  {MdmCommandPlayLostModeSound, "PLAY_LOST_MODE_SOUND"},
		"channel DEVICE":        {MdmCommandChannelDevice, "DEVICE"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act / Assert
			if c.got != c.want {
				t.Errorf("got %q, want %q", c.got, c.want)
			}
		})
	}
	if MaxMdmCommandTargets != 100 {
		t.Errorf("MaxMdmCommandTargets = %d, want 100", MaxMdmCommandTargets)
	}
}

func TestMdmCommandDeviceStatus_MatchesObservedValues(t *testing.T) {
	// Arrange: 実際の応答の値（✅ demo 2026-12-15: 紛失モードの 3 コマンドとも perDeviceStatus[].status が
	// "ACKNOWLEDGED"）。DocC の取得の例は "Acknowledged" / "Error" だが、実際の応答と大文字小文字が異なる。
	// PENDING は ERASE_DEVICE の実行で、応答していない端末の値（✅ demo 2026-12-15）。
	// ERROR は未観測で、ACKNOWLEDGED と同じ表記と仮定している（❓）。
	cases := map[string]struct{ got, want string }{
		"Acknowledged": {MdmCommandDeviceStatusAcknowledged, "ACKNOWLEDGED"},
		"Pending":      {MdmCommandDeviceStatusPending, "PENDING"},
		"Error":        {MdmCommandDeviceStatusError, "ERROR"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act / Assert
			if c.got != c.want {
				t.Errorf("got %q, want %q", c.got, c.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 送信前の検証（Req 2）

func TestValidateMdmCommandInput_RejectsInvalidInput(t *testing.T) {
	cases := map[string]ExecuteMdmCommandInput{
		"種別が空のとき (2.1)":                 {SerialNumbers: []string{"SN1"}},
		"シリアルが nil のとき (2.2)":           {CommandType: MdmCommandPlayLostModeSound},
		"シリアルが 0 件のとき (2.2)":            {CommandType: MdmCommandPlayLostModeSound, SerialNumbers: []string{}},
		"シリアルが 101 件のとき (2.3)":          {CommandType: MdmCommandPlayLostModeSound, SerialNumbers: serials(101)},
		"空のシリアルを含むとき (2.4)":             {CommandType: MdmCommandPlayLostModeSound, SerialNumbers: []string{"SN1", "", "SN3"}},
		"紛失モードで Params が nil のとき (2.5)": {CommandType: MdmCommandEnableLostMode, SerialNumbers: []string{"SN1"}},
		"紛失モードで message と phoneNumber が空のとき (2.5)": {
			CommandType: MdmCommandEnableLostMode, SerialNumbers: []string{"SN1"},
			Params: &MdmCommandParams{Footnote: "only a footnote"},
		},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			err := validateMdmCommandInput(in)
			// Assert (2.7)
			if !errors.Is(err, ErrInvalidMdmCommand) {
				t.Fatalf("err = %v, want ErrInvalidMdmCommand", err)
			}
		})
	}
}

func TestValidateMdmCommandInput_AcceptsValidInput(t *testing.T) {
	cases := map[string]ExecuteMdmCommandInput{
		"シリアルがちょうど 100 件のとき (2.6)": {CommandType: MdmCommandPlayLostModeSound, SerialNumbers: serials(100)},
		"シリアルが 1 件のとき":             {CommandType: MdmCommandDisableLostMode, SerialNumbers: []string{"SN1"}},
		"定数に無い種別のとき (1.9)":         {CommandType: "FUTURE_COMMAND", SerialNumbers: []string{"SN1"}},
		"紛失モードで message だけのとき": {
			CommandType: MdmCommandEnableLostMode, SerialNumbers: []string{"SN1"},
			Params: &MdmCommandParams{Message: "Return to IT"},
		},
		"紛失モードで phoneNumber だけのとき": {
			CommandType: MdmCommandEnableLostMode, SerialNumbers: []string{"SN1"},
			Params: &MdmCommandParams{PhoneNumber: "1-800-555-0199"},
		},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			err := validateMdmCommandInput(in)
			// Assert
			if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
		})
	}
}

func TestValidateMdmCommandInput_ErrorOmitsParameterValues(t *testing.T) {
	// Arrange: パラメータに値を入れたまま、別の理由で検証に落とす（2.8）。
	params := &MdmCommandParams{
		NewPassword:     "new-SECRET-1",
		CurrentPassword: "current-SECRET-2",
		Password:        "fw-SECRET-3",
		Footnote:        "footnote-SECRET-4",
		KeyType:         "key-SECRET-5",
	}
	cases := map[string]ExecuteMdmCommandInput{
		"シリアルが 0 件":    {CommandType: MdmCommandSetFirmwarePassword, Params: params},
		"空のシリアル":       {CommandType: MdmCommandSetRecoveryLock, SerialNumbers: []string{""}, Params: params},
		"紛失モードの必須項目なし": {CommandType: MdmCommandEnableLostMode, SerialNumbers: []string{"SN1"}, Params: params},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			err := validateMdmCommandInput(in)
			// Assert
			if err == nil {
				t.Fatal("err = nil, want an input error")
			}
			if strings.Contains(err.Error(), "SECRET") {
				t.Errorf("error message contains a parameter value: %q", err.Error())
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 実行（Req 1 / 2 / 5.1 / 5.2）

func TestExecuteMdmCommand_SendsDocCRequestBody(t *testing.T) {
	// Arrange: DocC の要求例と同じ入力（1.1）。
	f, svc := newFakeAPI(t, http.StatusCreated, doccExecuteResponse)
	in := ExecuteMdmCommandInput{
		CommandType:   MdmCommandDeviceLock,
		Channel:       MdmCommandChannelDevice,
		SerialNumbers: []string{"DNQG1234ABCD", "FVFX5678EFGH"},
		Params: &MdmCommandParams{
			Message:     "This device has been locked by your administrator.",
			PhoneNumber: "1-800-555-0199",
		},
	}
	// Act
	if _, err := svc.ExecuteMdmCommand(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	// Assert
	req := f.request(t, 0)
	if req.Method != http.MethodPost || req.EscapedPath != "/v1/mdmCommandExecutions" {
		t.Errorf("sent %s %s, want POST /v1/mdmCommandExecutions", req.Method, req.EscapedPath)
	}
	if got, want := jsonValue(t, req.Body), jsonValue(t, []byte(doccExecuteRequest)); !reflect.DeepEqual(got, want) {
		t.Errorf("body differs from Apple's example:\n got: %s\nwant: %s", req.Body, doccExecuteRequest)
	}
}

func TestExecuteMdmCommand_Channel(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"未指定のとき DEVICE を送る (1.2)": {"", "DEVICE"},
		"指定したときその値を送る (1.3)":      {"USER", "USER"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			f, svc := newFakeAPI(t, http.StatusCreated, doccExecuteResponse)
			// Act
			_, err := svc.ExecuteMdmCommand(context.Background(), ExecuteMdmCommandInput{
				CommandType: MdmCommandDisableLostMode, Channel: c.in, SerialNumbers: []string{"SN1"},
			})
			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if got := sentAttributes(t, f.request(t, 0).Body)["channel"]; got != c.want {
				t.Errorf("channel = %v, want %q", got, c.want)
			}
		})
	}
}

func TestExecuteMdmCommand_OmitsCommandParamWhenParamsNil(t *testing.T) {
	// Arrange (1.4)
	f, svc := newFakeAPI(t, http.StatusCreated, doccExecuteResponse)
	// Act
	_, err := svc.ExecuteMdmCommand(context.Background(), ExecuteMdmCommandInput{
		CommandType: MdmCommandClearPasscode, SerialNumbers: []string{"SN1"},
	})
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sentAttributes(t, f.request(t, 0).Body)["commandParam"]; ok {
		t.Errorf("commandParam sent although Params is nil: %s", f.request(t, 0).Body)
	}
}

func TestExecuteMdmCommand_SendsExplicitFalse(t *testing.T) {
	// Arrange (1.5)
	f, svc := newFakeAPI(t, http.StatusCreated, doccExecuteResponse)
	// Act
	_, err := svc.ExecuteMdmCommand(context.Background(), ExecuteMdmCommandInput{
		CommandType: MdmCommandEraseDevice, SerialNumbers: []string{"SN1"},
		Params: &MdmCommandParams{PreserveDataPlan: boolPtr(false), DisallowProximitySetup: boolPtr(true)},
	})
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	param, _ := sentAttributes(t, f.request(t, 0).Body)["commandParam"].(map[string]any)
	if v, ok := param["preserveDataPlan"]; !ok || v != false {
		t.Errorf("preserveDataPlan = %v (present %v), want false", v, ok)
	}
	if v := param["disallowProximitySetup"]; v != true {
		t.Errorf("disallowProximitySetup = %v, want true", v)
	}
	if len(param) != 2 {
		t.Errorf("commandParam = %v, want only the two Booleans", param)
	}
}

func TestExecuteMdmCommand_DecodesDocCResponse(t *testing.T) {
	// Arrange (1.6)
	_, svc := newFakeAPI(t, http.StatusCreated, doccExecuteResponse)
	// Act
	exec, err := svc.ExecuteMdmCommand(context.Background(), ExecuteMdmCommandInput{
		CommandType: MdmCommandPlayLostModeSound, SerialNumbers: []string{"DNQG1234ABCD", "FVFX5678EFGH"},
	})
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	a := exec.Attributes
	if exec.ID != "A3C7E49F18DB4B2FA6D8E91C53720BDE" || exec.Type != "mdmCommandExecutions" ||
		a.CommandType != MdmCommandDeviceLock || a.Channel != MdmCommandChannelDevice ||
		a.DevicesAccepted != 2 || a.DevicesRejected != 0 {
		t.Errorf("execution = %+v", exec)
	}
}

func TestExecuteMdmCommand_ReturnsAPIErrorWithStatusAndCode(t *testing.T) {
	// Arrange (1.7)
	_, svc := newFakeAPI(t, http.StatusUnprocessableEntity,
		`{"errors":[{"status":"422","code":"ENTITY_UNPROCESSABLE","title":"t","detail":"d"}]}`)
	// Act
	_, err := svc.ExecuteMdmCommand(context.Background(), ExecuteMdmCommandInput{
		CommandType: MdmCommandDisableLostMode, SerialNumbers: []string{"SN1"},
	})
	// Assert
	var ae *applebusiness.APIError
	if !errors.As(err, &ae) || ae.StatusCode != http.StatusUnprocessableEntity ||
		len(ae.Errors) != 1 || ae.Errors[0].Code != "ENTITY_UNPROCESSABLE" {
		t.Fatalf("err = %v, want *APIError 422 ENTITY_UNPROCESSABLE", err)
	}
}

func TestExecuteMdmCommand_SendsUnknownCommandTypeUnchanged(t *testing.T) {
	// Arrange (1.9)
	f, svc := newFakeAPI(t, http.StatusCreated, doccExecuteResponse)
	// Act
	_, err := svc.ExecuteMdmCommand(context.Background(), ExecuteMdmCommandInput{
		CommandType: "FUTURE_COMMAND", SerialNumbers: []string{"SN1"},
	})
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if got := sentAttributes(t, f.request(t, 0).Body)["commandType"]; got != "FUTURE_COMMAND" {
		t.Errorf("commandType = %v, want FUTURE_COMMAND", got)
	}
}

func TestExecuteMdmCommand_InvalidInputSendsNoRequest(t *testing.T) {
	cases := map[string]ExecuteMdmCommandInput{
		"種別が空 (2.1)":         {SerialNumbers: []string{"SN1"}},
		"シリアルが 0 件 (2.2)":    {CommandType: MdmCommandPlayLostModeSound},
		"シリアルが 101 件 (2.3)":  {CommandType: MdmCommandPlayLostModeSound, SerialNumbers: serials(101)},
		"空のシリアル (2.4)":       {CommandType: MdmCommandPlayLostModeSound, SerialNumbers: []string{""}},
		"紛失モードの必須項目なし (2.5)": {CommandType: MdmCommandEnableLostMode, SerialNumbers: []string{"SN1"}},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			f, svc := newFakeAPI(t, http.StatusCreated, doccExecuteResponse)
			// Act
			_, err := svc.ExecuteMdmCommand(context.Background(), in)
			// Assert
			if !errors.Is(err, ErrInvalidMdmCommand) {
				t.Errorf("err = %v, want ErrInvalidMdmCommand", err)
			}
			if n := f.count(); n != 0 {
				t.Errorf("server received %d request(s), want 0", n)
			}
		})
	}
}

func TestExecuteMdmCommand_SendsExactly100Targets(t *testing.T) {
	// Arrange (2.6)
	f, svc := newFakeAPI(t, http.StatusCreated, doccExecuteResponse)
	// Act
	_, err := svc.ExecuteMdmCommand(context.Background(), ExecuteMdmCommandInput{
		CommandType: MdmCommandPlayLostModeSound, SerialNumbers: serials(100),
	})
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	targets, _ := sentAttributes(t, f.request(t, 0).Body)["targets"].([]any)
	if len(targets) != 100 {
		t.Errorf("sent %d targets, want 100", len(targets))
	}
}

func TestExecuteMdmCommand_DoesNotRetryOn5xx(t *testing.T) {
	// Arrange (5.1)
	f, svc := newFakeAPI(t, http.StatusInternalServerError, `{"errors":[{"status":"500","code":"INTERNAL_ERROR"}]}`)
	// Act
	_, err := svc.ExecuteMdmCommand(context.Background(), ExecuteMdmCommandInput{
		CommandType: MdmCommandDisableLostMode, SerialNumbers: []string{"SN1"},
	})
	// Assert
	var ae *applebusiness.APIError
	if !errors.As(err, &ae) || ae.StatusCode != http.StatusInternalServerError {
		t.Errorf("err = %v, want *APIError 500", err)
	}
	if n := f.count(); n != 1 {
		t.Errorf("server received %d POST(s), want 1", n)
	}
}

func TestExecuteMdmCommand_RetriesOn429(t *testing.T) {
	// Arrange (5.2): 1 回目は 429（Retry-After: 1）、2 回目は 201。
	f := &fakeAPI{respond: func(n int, _ *http.Request) (int, http.Header, string) {
		if n == 0 {
			return http.StatusTooManyRequests, http.Header{"Retry-After": {"1"}}, `{"errors":[{"status":"429","code":"RATE_LIMIT_EXCEEDED"}]}`
		}
		return http.StatusCreated, nil, doccExecuteResponse
	}}
	svc := New(testutil.NewClient(t, f))
	// Act
	exec, err := svc.ExecuteMdmCommand(context.Background(), ExecuteMdmCommandInput{
		CommandType: MdmCommandDisableLostMode, SerialNumbers: []string{"SN1"},
	})
	// Assert
	if err != nil || exec == nil {
		t.Fatalf("exec = %v, err = %v, want the 201 response", exec, err)
	}
	if n := f.count(); n != 2 {
		t.Errorf("server received %d POST(s), want 2", n)
	}
}

// ---------------------------------------------------------------------------
// 実行状態の取得（Req 3）

func TestGetMdmCommandExecution_EscapesID(t *testing.T) {
	// Arrange (3.1)
	f, svc := newFakeAPI(t, http.StatusOK, doccGetResponse)
	// Act
	if _, err := svc.GetMdmCommandExecution(context.Background(), "a/b c"); err != nil {
		t.Fatal(err)
	}
	// Assert
	req := f.request(t, 0)
	if req.Method != http.MethodGet || req.EscapedPath != "/v1/mdmCommandExecutions/a%2Fb%20c" {
		t.Errorf("sent %s %s, want GET /v1/mdmCommandExecutions/a%%2Fb%%20c", req.Method, req.EscapedPath)
	}
}

func TestGetMdmCommandExecution_DecodesDocCResponse(t *testing.T) {
	// Arrange (3.2 / 3.3 / 3.4)
	_, svc := newFakeAPI(t, http.StatusOK, doccGetResponse)
	// Act
	exec, err := svc.GetMdmCommandExecution(context.Background(), "A3C7E49F18DB4B2FA6D8E91C53720BDE")
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := MdmCommandExecutionAttributes{
		CommandType:     MdmCommandDeviceLock,
		Channel:         MdmCommandChannelDevice,
		CreatedDateTime: "2026-09-15T14:30:00Z",
		StatusSummary:   &MdmCommandStatusSummary{Total: 2, Pending: 0, Acknowledged: 1, Error: 1},
		PerDeviceStatus: []MdmPerDeviceStatus{
			// DocC の例の表記のまま（実際の応答の表記は TestGetMdmCommandExecution_DecodesObservedResponse）。
			{SerialNumber: "DNQG1234ABCD", Status: "Acknowledged", RespondedAtDateTime: "2026-09-15T14:31:12Z"},
			{SerialNumber: "FVFX5678EFGH", Status: "Error", RespondedAtDateTime: "2026-09-15T14:31:45Z",
				ErrorChain: []MdmErrorChainItem{{LocalizedDescription: "The device is not supervised.", ErrorCode: 12064, ErrorDomain: "MCMDMErrorDomain"}}},
		},
	}
	if exec.ID != "A3C7E49F18DB4B2FA6D8E91C53720BDE" || !reflect.DeepEqual(exec.Attributes, want) {
		t.Errorf("got  %+v\nwant %+v", exec.Attributes, want)
	}
}

func TestGetMdmCommandExecution_DecodesObservedResponse(t *testing.T) {
	// Arrange: 実際の応答の形（✅ demo 2026-12-15 の ENABLE_LOST_MODE。ID とシリアルは架空の値に置き換えた）。
	// ID は小文字の UUID、channel は小文字、受付数・拒否数は 0、status はすべて大文字。
	const id = "3f2b8c1e-7d4a-4c6b-9e2f-1a5d8b7c6e40"
	_, svc := newFakeAPI(t, http.StatusOK, `{"data":{"type":"mdmCommandExecutions","id":"`+id+`","attributes":{
		"commandType":"ENABLE_LOST_MODE","channel":"device","devicesAccepted":0,"devicesRejected":0,
		"createdDateTime":"2026-12-15T09:43:01.63Z",
		"statusSummary":{"total":1,"pending":0,"acknowledged":1,"error":0},
		"perDeviceStatus":[{"serialNumber":"SN000","status":"ACKNOWLEDGED","respondedAtDateTime":"2026-12-15T09:43:03.428Z"}]}}}`)
	// Act
	exec, err := svc.GetMdmCommandExecution(context.Background(), id)
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	ds := exec.Attributes.PerDeviceStatus
	if exec.ID != id || len(ds) != 1 || ds[0].Status != MdmCommandDeviceStatusAcknowledged {
		t.Errorf("got id %q, perDeviceStatus %+v; want status %q", exec.ID, ds, MdmCommandDeviceStatusAcknowledged)
	}
}

func TestGetMdmCommandExecution_DecodesErrorAndCounts(t *testing.T) {
	// Arrange (3.4): DocC の取得の例に無い属性も返ったとき。
	_, svc := newFakeAPI(t, http.StatusOK, `{"data":{"type":"mdmCommandExecutions","id":"X","attributes":{
		"devicesAccepted":1,"devicesRejected":2,"error":"something failed"}}}`)
	// Act
	exec, err := svc.GetMdmCommandExecution(context.Background(), "X")
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if a := exec.Attributes; a.DevicesAccepted != 1 || a.DevicesRejected != 2 || a.Error != "something failed" {
		t.Errorf("attributes = %+v", a)
	}
}

func TestGetMdmCommandExecution_StatusSummaryNilWhenAbsent(t *testing.T) {
	cases := map[string]struct {
		body    string
		wantNil bool
	}{
		"statusSummary が無いとき nil (3.5)": {`{"data":{"type":"mdmCommandExecutions","id":"X","attributes":{"commandType":"DEVICE_LOCK"}}}`, true},
		"全項目 0 のとき nil でない (3.5)":       {`{"data":{"type":"mdmCommandExecutions","id":"X","attributes":{"statusSummary":{"total":0,"pending":0,"acknowledged":0,"error":0}}}}`, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			_, svc := newFakeAPI(t, http.StatusOK, c.body)
			// Act
			exec, err := svc.GetMdmCommandExecution(context.Background(), "X")
			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if got := exec.Attributes.StatusSummary == nil; got != c.wantNil {
				t.Errorf("StatusSummary == nil is %v, want %v", got, c.wantNil)
			}
		})
	}
}

func TestGetMdmCommandExecution_NotFound(t *testing.T) {
	// Arrange (3.6)
	_, svc := newFakeAPI(t, http.StatusNotFound, `{"errors":[{"status":"404","code":"NOT_FOUND"}]}`)
	// Act
	_, err := svc.GetMdmCommandExecution(context.Background(), "missing")
	// Assert
	if !applebusiness.IsNotFound(err) {
		t.Errorf("err = %v, want IsNotFound", err)
	}
}

func TestGetMdmCommandExecution_IgnoresUnknownKeys(t *testing.T) {
	// Arrange (3.7)
	_, svc := newFakeAPI(t, http.StatusOK, `{"data":{"type":"mdmCommandExecutions","id":"X","attributes":{
		"commandType":"DEVICE_LOCK","futureAttribute":{"a":1},
		"statusSummary":{"total":1,"pending":1,"acknowledged":0,"error":0,"futureCount":3},
		"perDeviceStatus":[{"serialNumber":"SN1","status":"Pending","futureKey":true}]}},"meta":{"x":1}}`)
	// Act
	exec, err := svc.GetMdmCommandExecution(context.Background(), "X")
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if a := exec.Attributes; a.CommandType != MdmCommandDeviceLock || a.StatusSummary == nil || a.StatusSummary.Pending != 1 ||
		len(a.PerDeviceStatus) != 1 || a.PerDeviceStatus[0].Status != "Pending" {
		t.Errorf("attributes = %+v", a)
	}
}

// ---------------------------------------------------------------------------
// 待機（Req 4）

// executionBody は statusSummary（summary が空文字列なら無し）と error を持つ取得の応答を作る。
func executionBody(summary, execErr string) string {
	attrs := `"commandType":"DEVICE_LOCK"`
	if summary != "" {
		attrs += `,"statusSummary":` + summary
	}
	if execErr != "" {
		attrs += `,"error":"` + execErr + `"`
	}
	return `{"data":{"type":"mdmCommandExecutions","id":"E1","attributes":{` + attrs + `}}}`
}

const (
	summaryPending1 = `{"total":1,"pending":1,"acknowledged":0,"error":0}`
	summaryPending0 = `{"total":1,"pending":0,"acknowledged":1,"error":0}`
)

// sequenceAPI は n 回目の取得に bodies[n]（尽きたら最後の要素）を 200 で返す偽の API サーバと Service を返す。
func sequenceAPI(t *testing.T, bodies ...string) (*fakeAPI, *Service) {
	t.Helper()
	f := &fakeAPI{respond: func(n int, _ *http.Request) (int, http.Header, string) {
		return http.StatusOK, nil, bodies[min(n, len(bodies)-1)]
	}}
	return f, New(testutil.NewClient(t, f))
}

func TestPollMdmCommandExecution_WaitsUntilPendingIsZero(t *testing.T) {
	// Arrange (4.1 / 4.2 / 4.3): summary 無し → pending 1 → pending 0。
	f, svc := sequenceAPI(t, executionBody("", ""), executionBody(summaryPending1, ""), executionBody(summaryPending0, ""))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Act
	exec, err := svc.PollMdmCommandExecution(ctx, "E1", time.Millisecond)
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if exec.Attributes.StatusSummary == nil || exec.Attributes.StatusSummary.Pending != 0 {
		t.Errorf("returned %+v, want the pending 0 state", exec.Attributes)
	}
	if n := f.count(); n != 3 {
		t.Errorf("GET sent %d times, want 3", n)
	}
	if req := f.request(t, 0); req.Method != http.MethodGet || req.EscapedPath != "/v1/mdmCommandExecutions/E1" {
		t.Errorf("sent %s %s", req.Method, req.EscapedPath)
	}
}

func TestPollMdmCommandExecution_StopsWhenExecutionErrorIsSet(t *testing.T) {
	// Arrange (4.4): pending が残っていても error があれば終える。
	f, svc := sequenceAPI(t, executionBody(summaryPending1, "execution failed"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Act
	exec, err := svc.PollMdmCommandExecution(ctx, "E1", time.Millisecond)
	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if exec.Attributes.Error != "execution failed" {
		t.Errorf("Error = %q", exec.Attributes.Error)
	}
	if n := f.count(); n != 1 {
		t.Errorf("GET sent %d times, want 1", n)
	}
}

func TestPollMdmCommandExecution_ReturnsLastStateWhenDeadlinePasses(t *testing.T) {
	// Arrange (4.5): 常に pending 1。
	_, svc := sequenceAPI(t, executionBody(summaryPending1, ""))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	// Act
	exec, err := svc.PollMdmCommandExecution(ctx, "E1", 5*time.Millisecond)
	// Assert
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}
	if exec == nil || exec.Attributes.StatusSummary == nil || exec.Attributes.StatusSummary.Pending != 1 {
		t.Errorf("returned %v, want the last pending 1 state", exec)
	}
}

func TestPollMdmCommandExecution_ReturnsNilWhenCanceledBeforeFirstGet(t *testing.T) {
	// Arrange (4.5): 1 回も取得できていない。
	_, svc := sequenceAPI(t, executionBody(summaryPending1, ""))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// Act
	exec, err := svc.PollMdmCommandExecution(ctx, "E1", time.Millisecond)
	// Assert
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if exec != nil {
		t.Errorf("returned %+v, want nil", exec)
	}
}

func TestPollMdmCommandExecution_ReturnsLastStateWhenGetFails(t *testing.T) {
	// Arrange (4.6): 1 回目は pending 1、2 回目は 404。
	f := &fakeAPI{respond: func(n int, _ *http.Request) (int, http.Header, string) {
		if n == 0 {
			return http.StatusOK, nil, executionBody(summaryPending1, "")
		}
		return http.StatusNotFound, nil, `{"errors":[{"status":"404","code":"NOT_FOUND"}]}`
	}}
	svc := New(testutil.NewClient(t, f))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Act
	exec, err := svc.PollMdmCommandExecution(ctx, "E1", time.Millisecond)
	// Assert
	if !applebusiness.IsNotFound(err) {
		t.Errorf("err = %v, want IsNotFound", err)
	}
	if exec == nil || exec.Attributes.StatusSummary == nil || exec.Attributes.StatusSummary.Pending != 1 {
		t.Errorf("returned %v, want the first (pending 1) state", exec)
	}
	if n := f.count(); n != 2 {
		t.Errorf("GET sent %d times, want 2", n)
	}
}

func TestPollMdmCommandExecution_DefaultIntervalIs10Seconds(t *testing.T) {
	// Assert (4.7)
	if mdmCommandPollDefaultInterval != 10*time.Second {
		t.Errorf("default interval = %v, want 10s", mdmCommandPollDefaultInterval)
	}
}

func TestPollMdmCommandExecution_UsesDefaultIntervalWhenNotPositive(t *testing.T) {
	for _, interval := range []time.Duration{0, -time.Second} {
		t.Run(interval.String(), func(t *testing.T) {
			// Arrange (4.7): 既定の間隔を短くし、0 以下の指定で既定が使われることを確かめる。
			old := mdmCommandPollDefaultInterval
			mdmCommandPollDefaultInterval = time.Millisecond
			t.Cleanup(func() { mdmCommandPollDefaultInterval = old })
			f, svc := sequenceAPI(t, executionBody(summaryPending1, ""), executionBody(summaryPending0, ""))
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			// Act
			_, err := svc.PollMdmCommandExecution(ctx, "E1", interval)
			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if n := f.count(); n != 2 {
				t.Errorf("GET sent %d times, want 2", n)
			}
		})
	}
}

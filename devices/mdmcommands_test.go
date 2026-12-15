package devices

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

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
	// Arrange: DocC（MdmCommandType / MdmCommandExecutionCreateRequest の例 / 取得の例）に書かれた値。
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
		"status Acknowledged":   {MdmCommandDeviceStatusAcknowledged, "Acknowledged"},
		"status Error":          {MdmCommandDeviceStatusError, "Error"},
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

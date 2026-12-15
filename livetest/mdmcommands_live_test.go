//go:build livetest

// デバイス管理コマンド（Apple Business API 2.9）の実テナント確認。
// 1〜3 段目は可逆なコマンド（紛失モードの有効化・音・解除）まで、4 段目は使い捨ての iPhone 1 台に限って
// CLEAR_PASSCODE / ERASE_DEVICE を送る。どの段も環境変数で明示的に有効にしたときだけコマンドを送る。
// 段と環境変数は README.md の「デバイス管理コマンド」を参照。
// 設計: docs/specs/68-api-2-9-mdm-commands/design.md の「MdmCommands Livetest」。
package livetest

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hitoshiichikawa/apple-business-go/applebusiness"
	"github.com/hitoshiichikawa/apple-business-go/devices"
)

// 送信を有効にする環境変数。
const (
	envMdmCommands     = "AXM_LIVETEST_MDM_COMMANDS"      // 1 で送信を許可する（全段に共通）
	envLostModeSerial  = "AXM_LIVETEST_LOST_MODE_SERIAL"  // 3 段目: 紛失モードを試す端末
	envLostModeRecover = "AXM_LIVETEST_LOST_MODE_RECOVER" // 3 段目の復旧: 解除だけを送る端末
)

const (
	// unknownSerial は組織に無いはずのシリアル。送る前に 404 であることを確かめる。
	unknownSerial = "ZZLIVETEST00"
	// unknownSerialWait は、組織に無いシリアル宛ての実行で pending が 0 になるかを見る時間。
	unknownSerialWait = 2 * time.Minute
	// observeInterval は記録のための取得の間隔。demo の 429（Retry-After: 60）を避けるため長めにする。
	observeInterval = 15 * time.Second
	// lostModeWait は、3 段目の各段階・後始末・復旧で、送信と全端末の応答を待つ上限。
	lostModeWait = 5 * time.Minute
)

// lostModeMessage は紛失モードの画面に出す文言。
const lostModeMessage = "apple-business-go livetest: Lost Mode will be disabled automatically."

// ---------------------------------------------------------------------------
// 送信の結果の判定（Req 6.6 / 6.9 / 8.18）

// sendOutcome は、コマンドが Apple に受け付けられたかの判定。
type sendOutcome int

const (
	sendUnknown     sendOutcome = iota // 受け付けられたか分からない（既定）
	sendAccepted                       // 受け付けられた
	sendNotAccepted                    // 受け付けられなかったと確定した
)

func (o sendOutcome) String() string {
	switch o {
	case sendAccepted:
		return "accepted"
	case sendNotAccepted:
		return "not accepted"
	default:
		return "unknown"
	}
}

// classifyMdmSend は、1 台に送ったコマンドの結果を分ける。受け付けられなかったと言い切れるのは、
// 4xx（再送が尽きた 429 を含む。429 は処理されなかった）と、201 で受付 0 件・拒否 1 件の応答だけ。
// 5xx は *applebusiness.APIError でも「不明」: POST の 5xx は処理済みの可能性があり、コアは再送せずに返す。
func classifyMdmSend(exec *devices.MdmCommandExecution, err error) sendOutcome {
	if err != nil {
		var ae *applebusiness.APIError
		if errors.As(err, &ae) && ae.StatusCode >= 400 && ae.StatusCode < 500 {
			return sendNotAccepted
		}
		return sendUnknown
	}
	if exec == nil {
		return sendUnknown
	}
	switch a := exec.Attributes; {
	case a.DevicesAccepted == 1:
		return sendAccepted
	case a.DevicesAccepted == 0 && a.DevicesRejected == 1:
		return sendNotAccepted
	default:
		return sendUnknown
	}
}

// ---------------------------------------------------------------------------
// 送信の入口（Req 6.2 / 6.7 / 8.17）

// requireMdmCommands は、送信を許可する環境変数が 1 でなければテストを Skip する。
func requireMdmCommands(t *testing.T) {
	t.Helper()
	if os.Getenv(envMdmCommands) != "1" {
		t.Skipf("%s is not 1; no device management command is sent", envMdmCommands)
	}
}

// sendLiveCommand は livetest からのコマンド送信の唯一の入口。送信を許可する環境変数を確かめ（二重の守り）、
// 許可リストに無い種別は送らずにテストを失敗させる。
func sendLiveCommand(ctx context.Context, t *testing.T, svc *devices.Service, in devices.ExecuteMdmCommandInput) (*devices.MdmCommandExecution, error) {
	t.Helper()
	requireMdmCommands(t)
	switch in.CommandType {
	case devices.MdmCommandPlayLostModeSound, devices.MdmCommandEnableLostMode, devices.MdmCommandDisableLostMode:
	default:
		t.Fatalf("livetest does not send %q", in.CommandType)
	}
	t.Logf("sending %s to %v", in.CommandType, in.SerialNumbers)
	return svc.ExecuteMdmCommand(ctx, in)
}

// ---------------------------------------------------------------------------
// 記録

// summaryString は statusSummary を 1 行にする。
func summaryString(s *devices.MdmCommandStatusSummary) string {
	if s == nil {
		return "none"
	}
	return fmt.Sprintf("total=%d pending=%d acknowledged=%d error=%d", s.Total, s.Pending, s.Acknowledged, s.Error)
}

// logMdmExecution は実行の状態を記録する（成否は判定しない）。
func logMdmExecution(t *testing.T, label string, exec *devices.MdmCommandExecution) {
	t.Helper()
	if exec == nil {
		t.Logf("%s: no execution", label)
		return
	}
	a := exec.Attributes
	t.Logf("%s: id=%s commandType=%s channel=%s devicesAccepted=%d devicesRejected=%d error=%q createdDateTime=%s statusSummary=%s",
		label, exec.ID, a.CommandType, a.Channel, a.DevicesAccepted, a.DevicesRejected, a.Error, a.CreatedDateTime, summaryString(a.StatusSummary))
	for _, d := range a.PerDeviceStatus {
		t.Logf("%s: device %s status=%q respondedAtDateTime=%s", label, d.SerialNumber, d.Status, d.RespondedAtDateTime)
		for _, e := range d.ErrorChain {
			t.Logf("%s:   errorChain errorCode=%d errorDomain=%s localizedDescription=%q", label, e.ErrorCode, e.ErrorDomain, e.LocalizedDescription)
		}
	}
}

// acknowledgedOne は、1 台宛ての実行がその 1 台に受領されたかを返す。
func acknowledgedOne(exec *devices.MdmCommandExecution) bool {
	return exec != nil && exec.Attributes.StatusSummary != nil && exec.Attributes.StatusSummary.Acknowledged == 1
}

// waitMdmCommand は全端末の応答を待ち（期限 lostModeWait、間隔は SDK の既定）、最後の状態を記録して返す。
func waitMdmCommand(t *testing.T, svc *devices.Service, label, id string) *devices.MdmCommandExecution {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), lostModeWait)
	defer cancel()
	exec, err := svc.PollMdmCommandExecution(ctx, id, 0)
	if err != nil {
		logResult(t, label+": PollMdmCommandExecution", err)
	}
	logMdmExecution(t, label+": result", exec)
	return exec
}

// ---------------------------------------------------------------------------
// 1 段目: 存在しない実行 ID（Req 6.1）

func TestMdmCommandExecution_BogusID_IsNotFound(t *testing.T) {
	c := mustClient(t)
	// 実行 ID と同じ形（32 桁の 16 進数の大文字）の、存在しない ID。
	_, err := devices.New(c).GetMdmCommandExecution(ctxFor(t), strings.ToUpper(randHex(16)))
	if applebusiness.IsForbidden(err) {
		t.Skipf("GetMdmCommandExecution: 403 (permission) — %v", err)
	}
	if !applebusiness.IsNotFound(err) {
		t.Fatalf("want 404 IsNotFound, got %v", err)
	}
}

// ---------------------------------------------------------------------------
// 2 段目: 組織に無いシリアル宛ての PLAY_LOST_MODE_SOUND（Req 6.3。記録のみ）

func TestMdmCommand_UnknownSerial(t *testing.T) {
	requireMdmCommands(t)
	svc := devices.New(mustClient(t))
	ctx, cancel := context.WithTimeout(context.Background(), lostModeWait+unknownSerialWait)
	defer cancel()

	// 送る前に、組織に無いシリアルであることを確かめる（✅ #66: mdmDevices の ID はシリアル）。
	_, err := svc.MdmDeviceDetails(ctx, unknownSerial)
	switch {
	case applebusiness.IsForbidden(err):
		t.Skipf("MdmDeviceDetails: 403 (permission) — %v", err)
	case !applebusiness.IsNotFound(err):
		t.Fatalf("MdmDeviceDetails(%s) = %v, want 404; not sending", unknownSerial, err)
	}

	exec, err := sendLiveCommand(ctx, t, svc, devices.ExecuteMdmCommandInput{
		CommandType: devices.MdmCommandPlayLostModeSound, SerialNumbers: []string{unknownSerial},
	})
	logResult(t, "PLAY_LOST_MODE_SOUND to "+unknownSerial, err)
	logMdmExecution(t, "execute response", exec)
	if err != nil || exec == nil || exec.ID == "" {
		return
	}
	got, err := svc.GetMdmCommandExecution(ctx, exec.ID)
	logResult(t, "GetMdmCommandExecution", err)
	logMdmExecution(t, "first get", got)

	wctx, wcancel := context.WithTimeout(ctx, unknownSerialWait)
	defer wcancel()
	last, err := svc.PollMdmCommandExecution(wctx, exec.ID, observeInterval)
	logResult(t, "PollMdmCommandExecution", err)
	logMdmExecution(t, "after waiting", last)
	t.Logf("pending reached 0 within %v: %v", unknownSerialWait,
		err == nil && last != nil && last.Attributes.StatusSummary != nil && last.Attributes.StatusSummary.Pending == 0)
}

// ---------------------------------------------------------------------------
// 3 段目: 紛失モードの有効化 → 音 → 解除（Req 6.4–6.6 / 6.9 / 6.10）

func TestMdmCommand_LostModeCycle(t *testing.T) {
	serial := os.Getenv(envLostModeSerial)
	if serial == "" {
		t.Skipf("%s not set; Lost Mode is not tried", envLostModeSerial)
	}
	requireMdmCommands(t)
	svc := devices.New(mustClient(t))

	// 1. 前提: 監視下で、紛失モードでないこと（Req 6.5）。
	d, err := svc.MdmDeviceDetails(ctxFor(t), serial)
	if err != nil {
		t.Fatalf("MdmDeviceDetails(%s): %v; not sending", serial, err)
	}
	a := d.Attributes
	t.Logf("device %s: deviceName=%q isSupervised=%v lostModeStatus=%q lastCheckInDateTime=%s",
		serial, a.DeviceName, a.IsSupervised, a.LostModeStatus, a.LastCheckInDateTime)
	if !a.IsSupervised {
		t.Skipf("%s is not supervised; not sending", serial)
	}
	if a.LostModeStatus != devices.LostModeDisabled {
		t.Skipf("%s has lostModeStatus %q, want %s; not sending", serial, a.LostModeStatus, devices.LostModeDisabled)
	}

	// 2. 後始末を、有効化を送る前に登録する。判定の初期値は「不明」。
	enable, disabled := sendUnknown, false
	t.Cleanup(func() { cleanupLostMode(t, svc, serial, enable, disabled) })

	ctx, cancel := context.WithTimeout(context.Background(), lostModeWait)
	defer cancel()

	// 3. 有効化。受け付けられなければ再送せずに失敗させる。
	exec, err := sendLiveCommand(ctx, t, svc, devices.ExecuteMdmCommandInput{
		CommandType: devices.MdmCommandEnableLostMode, SerialNumbers: []string{serial},
		Params: &devices.MdmCommandParams{Message: lostModeMessage},
	})
	enable = classifyMdmSend(exec, err)
	logResult(t, "ENABLE_LOST_MODE", err)
	logMdmExecution(t, "ENABLE_LOST_MODE response", exec)
	if enable != sendAccepted {
		t.Fatalf("ENABLE_LOST_MODE was %v; not sending it again", enable)
	}
	if !acknowledgedOne(waitMdmCommand(t, svc, "ENABLE_LOST_MODE", exec.ID)) {
		t.Fatalf("ENABLE_LOST_MODE was not acknowledged within %v", lostModeWait)
	}

	// 4. 音（記録のみ）。
	exec, err = sendLiveCommand(ctx, t, svc, devices.ExecuteMdmCommandInput{
		CommandType: devices.MdmCommandPlayLostModeSound, SerialNumbers: []string{serial},
	})
	logResult(t, "PLAY_LOST_MODE_SOUND", err)
	logMdmExecution(t, "PLAY_LOST_MODE_SOUND response", exec)
	if classifyMdmSend(exec, err) == sendAccepted {
		waitMdmCommand(t, svc, "PLAY_LOST_MODE_SOUND", exec.ID)
	}

	// 5. 解除。確認できなければ後始末がもう一度送る。
	exec, err = sendLiveCommand(ctx, t, svc, devices.ExecuteMdmCommandInput{
		CommandType: devices.MdmCommandDisableLostMode, SerialNumbers: []string{serial},
	})
	logResult(t, "DISABLE_LOST_MODE", err)
	logMdmExecution(t, "DISABLE_LOST_MODE response", exec)
	if out := classifyMdmSend(exec, err); out != sendAccepted {
		t.Fatalf("DISABLE_LOST_MODE was %v; the cleanup sends it again", out)
	}
	if !acknowledgedOne(waitMdmCommand(t, svc, "DISABLE_LOST_MODE", exec.ID)) {
		t.Fatalf("DISABLE_LOST_MODE was not acknowledged within %v; the cleanup sends it again", lostModeWait)
	}
	disabled = true

	// 6. 端末の報告は遅れることがあるので、記録だけにする。
	if d, err := svc.MdmDeviceDetails(ctxFor(t), serial); err != nil {
		logResult(t, "MdmDeviceDetails after the cycle", err)
	} else {
		t.Logf("lostModeStatus after the cycle: %q (device reports can lag; not judged)", d.Attributes.LostModeStatus)
	}
}

// cleanupLostMode は、紛失モードの解除を確認できないまま終わったときに解除を送る（Req 6.6 / 6.9 / 6.10）。
// 送らないのは、解除を確認できたときと、有効化が受け付けられなかったと確定したときだけ。
// 本体の ctx は切れていることがあるので、独自の期限を使う。LostModeStatus を見て省くことはしない
// （端末の報告は遅れ、有効化がこれから届くことがある）。
func cleanupLostMode(t *testing.T, svc *devices.Service, serial string, enable sendOutcome, disabled bool) {
	t.Helper()
	if disabled || enable == sendNotAccepted {
		return
	}
	t.Logf("cleanup: ENABLE_LOST_MODE was %v and Lost Mode was not confirmed disabled; sending DISABLE_LOST_MODE", enable)
	ctx, cancel := context.WithTimeout(context.Background(), lostModeWait)
	defer cancel()
	exec, err := sendLiveCommand(ctx, t, svc, devices.ExecuteMdmCommandInput{
		CommandType: devices.MdmCommandDisableLostMode, SerialNumbers: []string{serial},
	})
	logResult(t, "cleanup: DISABLE_LOST_MODE", err)
	logMdmExecution(t, "cleanup: DISABLE_LOST_MODE response", exec)
	var last *devices.MdmCommandExecution
	if exec != nil && exec.ID != "" {
		last, err = svc.PollMdmCommandExecution(ctx, exec.ID, 0)
		if err != nil {
			logResult(t, "cleanup: PollMdmCommandExecution", err)
		}
		logMdmExecution(t, "cleanup: DISABLE_LOST_MODE result", last)
	}
	if acknowledgedOne(last) {
		return
	}
	msg := fmt.Sprintf("cleanup could not confirm that %s left Lost Mode. Recover with:\n  %s=1 %s=%s go test -tags livetest ./livetest -run 'TestMdmCommand_RecoverLostMode$' -v",
		serial, envMdmCommands, envLostModeRecover, serial)
	if enable == sendAccepted {
		t.Error(msg)
		return
	}
	// 有効化の結果が不明なときは、紛失モードでない端末へ解除を送った可能性がある（❓ 点 13）。記録だけにする。
	t.Log(msg)
}

// TestMdmCommand_RecoverLostMode は、紛失モードが残ったときに解除だけを送る（Req 6.8）。
func TestMdmCommand_RecoverLostMode(t *testing.T) {
	serial := os.Getenv(envLostModeRecover)
	if serial == "" {
		t.Skipf("%s not set", envLostModeRecover)
	}
	requireMdmCommands(t)
	svc := devices.New(mustClient(t))
	ctx, cancel := context.WithTimeout(context.Background(), lostModeWait)
	defer cancel()
	exec, err := sendLiveCommand(ctx, t, svc, devices.ExecuteMdmCommandInput{
		CommandType: devices.MdmCommandDisableLostMode, SerialNumbers: []string{serial},
	})
	logResult(t, "DISABLE_LOST_MODE", err)
	logMdmExecution(t, "DISABLE_LOST_MODE response", exec)
	if exec == nil || exec.ID == "" {
		t.Fatalf("DISABLE_LOST_MODE to %s returned no execution", serial)
	}
	last, err := svc.PollMdmCommandExecution(ctx, exec.ID, 0)
	if err != nil {
		logResult(t, "PollMdmCommandExecution", err)
	}
	logMdmExecution(t, "DISABLE_LOST_MODE result", last)
	if !acknowledgedOne(last) {
		t.Errorf("DISABLE_LOST_MODE to %s was not acknowledged within %v", serial, lostModeWait)
	}
}

// ---------------------------------------------------------------------------
// 認証情報なしで動くテスト

func TestClassifyMdmSend(t *testing.T) {
	apiErr := func(status int) error {
		return &applebusiness.APIError{StatusCode: status, Errors: []applebusiness.ErrorObject{{Code: "X"}}}
	}
	created := func(accepted, rejected int) *devices.MdmCommandExecution {
		return &devices.MdmCommandExecution{ID: "E1", Attributes: devices.MdmCommandExecutionAttributes{
			DevicesAccepted: accepted, DevicesRejected: rejected,
		}}
	}
	cases := map[string]struct {
		exec *devices.MdmCommandExecution
		err  error
		want sendOutcome
	}{
		"400 のとき受け付けられていない":               {nil, apiErr(400), sendNotAccepted},
		"403 のとき受け付けられていない":               {nil, apiErr(403), sendNotAccepted},
		"409 のとき受け付けられていない":               {nil, apiErr(409), sendNotAccepted},
		"422 のとき受け付けられていない":               {nil, apiErr(422), sendNotAccepted},
		"再送が尽きた 429 のとき受け付けられていない":        {nil, apiErr(429), sendNotAccepted},
		"包まれた 4xx のとき受け付けられていない":          {nil, fmt.Errorf("send: %w", apiErr(422)), sendNotAccepted},
		"500 のとき不明":                       {nil, apiErr(500), sendUnknown},
		"503 のとき不明":                       {nil, apiErr(503), sendUnknown},
		"ネットワークエラーのとき不明":                  {nil, &url.Error{Op: "Post", URL: "https://example.invalid", Err: errors.New("connection reset")}, sendUnknown},
		"ctx の期限切れのとき不明":                  {nil, context.DeadlineExceeded, sendUnknown},
		"応答の解析に失敗したとき不明":                  {nil, errors.New("applebusiness: decode response: unexpected EOF"), sendUnknown},
		"201 で受付 1 件のとき受け付けられた":           {created(1, 0), nil, sendAccepted},
		"201 で受付 0 件・拒否 1 件のとき受け付けられていない": {created(0, 1), nil, sendNotAccepted},
		"201 で受付も拒否も 0 件のとき不明":            {created(0, 0), nil, sendUnknown},
		"201 で受付 2 件のとき不明":                {created(2, 0), nil, sendUnknown},
		"応答もエラーも無いとき不明":                   {nil, nil, sendUnknown},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			got := classifyMdmSend(c.exec, c.err)
			// Assert
			if got != c.want {
				t.Errorf("classifyMdmSend = %v, want %v", got, c.want)
			}
		})
	}
}

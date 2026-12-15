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
	"unicode"

	"github.com/hitoshiichikawa/apple-business-go/applebusiness"
	"github.com/hitoshiichikawa/apple-business-go/devices"
)

// 送信を有効にする環境変数。
const (
	envMdmCommands     = "AXM_LIVETEST_MDM_COMMANDS"      // 1 で送信を許可する（全段に共通）
	envLostModeSerial  = "AXM_LIVETEST_LOST_MODE_SERIAL"  // 3 段目: 紛失モードを試す端末
	envLostModeRecover = "AXM_LIVETEST_LOST_MODE_RECOVER" // 3 段目の復旧: 解除だけを送る端末

	envDestructive       = "AXM_LIVETEST_DESTRUCTIVE"        // 4 段目: CLEAR_PASSCODE か ERASE_DEVICE
	envDestructiveSerial = "AXM_LIVETEST_DESTRUCTIVE_SERIAL" // 4 段目: 対象端末のシリアル
	envDestructiveIMEI   = "AXM_LIVETEST_DESTRUCTIVE_IMEI"   // 4 段目: 対象端末の IMEI（端末の画面から書き写す）
	envDestructiveWatch  = "AXM_LIVETEST_DESTRUCTIVE_WATCH"  // 4 段目の読み取り: 端末の状態の推移を記録する時間（例 30m）
)

const (
	// unknownSerial は組織に無いはずのシリアル。送る前に 404 であることを確かめる。
	unknownSerial = "ZZLIVETEST00"
	// unknownSerialWait は、組織に無いシリアル宛ての実行で pending が 0 になるかを見る時間。
	unknownSerialWait = 2 * time.Minute
	// observeInterval は記録のための取得の間隔。demo の 429（Retry-After: 60）を避けるため長めにする。
	observeInterval = 15 * time.Second
	// lostModeWait は、2・3 段目の 1 回の送信（429 の再送を含む）の上限と、3 段目の各段階で全端末の応答を待つ上限。
	// 後始末と復旧では、送信と応答の待ちを合わせた上限。送信は前の段階の期限を引き継がない（sendWithOwnDeadline）。
	lostModeWait = 5 * time.Minute
	// deviceReadWait は 4 段目で端末の情報を読む（送信前の確認・送信後の記録）上限。429 の待ちを見込む。
	deviceReadWait = 5 * time.Minute
	// clearPasscodeWait は 4 段目の CLEAR_PASSCODE で端末の応答を記録し続ける上限（記録のみ）。
	clearPasscodeWait = 5 * time.Minute
	// eraseWatchWait は、ERASE_DEVICE の送信から再登録（詳細が読めて lastEnrollment が変わる）までを記録する上限
	// （記録のみ）。✅ demo 2026-12-15: 消去の実行は PENDING のまま変わらず、詳細は 26 分後も 404 だった。
	eraseWatchWait = 40 * time.Minute
	// eraseWatchInterval は、端末の状態の推移を記録する取得の間隔。1 回に最大 3 件読むので、observeInterval より長くする。
	eraseWatchInterval = 30 * time.Second
	// maxWatch は、読み取りだけで推移を記録する時間（AXM_LIVETEST_DESTRUCTIVE_WATCH）の上限。
	maxWatch = 2 * time.Hour
	// imeiDigits は IMEI の桁数。
	imeiDigits = 15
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
	case devices.MdmCommandClearPasscode, devices.MdmCommandEraseDevice:
		// 4 段目: 指定の 1 種だけを、指定の 1 台だけに、送信直前の確認を通してから送る。
		kind, serial, imei := destructiveConfig(t)
		if in.CommandType != kind {
			t.Fatalf("%s is %s; not sending %s", envDestructive, kind, in.CommandType)
		}
		if len(in.SerialNumbers) != 1 || in.SerialNumbers[0] != serial { // 確認 1
			t.Fatalf("%s goes only to the one device in %s (%s); got targets %v", in.CommandType, envDestructiveSerial, serial, in.SerialNumbers)
		}
		checkDestructiveTarget(ctx, t, svc, serial, imei)
	default: // Mac 向けの 4 種と未知の種別
		t.Fatalf("livetest does not send %q", in.CommandType)
	}
	t.Logf("sending %s to %v", in.CommandType, in.SerialNumbers)
	return svc.ExecuteMdmCommand(ctx, in)
}

// sendWithOwnDeadline は、送信の直前に新しい期限（lostModeWait）を作って sendLiveCommand を呼ぶ。
// 前の段階の待機で期限を使い切ったまま送ると、送信が期限切れで「不明」になり、正常な実行が失敗と出るため。
func sendWithOwnDeadline(t *testing.T, svc *devices.Service, in devices.ExecuteMdmCommandInput) (*devices.MdmCommandExecution, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), lostModeWait)
	defer cancel()
	return sendLiveCommand(ctx, t, svc, in)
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
	// 実行 ID と同じ形（✅ demo 2026-12-15: 小文字の UUID）の、存在しない ID。
	h := randHex(16)
	bogus := h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
	_, err := devices.New(c).GetMdmCommandExecution(ctxFor(t), bogus)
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

	// 送る前に、組織に無いシリアルであることを確かめる（✅ #66: mdmDevices の ID はシリアル）。
	_, err := svc.MdmDeviceDetails(ctxFor(t), unknownSerial)
	switch {
	case applebusiness.IsForbidden(err):
		t.Skipf("MdmDeviceDetails: 403 (permission) — %v", err)
	case !applebusiness.IsNotFound(err):
		t.Fatalf("MdmDeviceDetails(%s) = %v, want 404; not sending", unknownSerial, err)
	}

	exec, err := sendWithOwnDeadline(t, svc, devices.ExecuteMdmCommandInput{
		CommandType: devices.MdmCommandPlayLostModeSound, SerialNumbers: []string{unknownSerial},
	})
	logResult(t, "PLAY_LOST_MODE_SOUND to "+unknownSerial, err)
	logMdmExecution(t, "execute response", exec)
	if err != nil || exec == nil || exec.ID == "" {
		return
	}
	got, err := svc.GetMdmCommandExecution(ctxFor(t), exec.ID)
	logResult(t, "GetMdmCommandExecution", err)
	logMdmExecution(t, "first get", got)

	// 待機は、前の取得の期限を引き継がずに unknownSerialWait だけ行う（下の記録が「2 分間」を意味するように）。
	wctx, wcancel := context.WithTimeout(context.Background(), unknownSerialWait)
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

	// 3〜5 の送信は、それぞれ送信の直前に新しい期限を作る（前の段階の待ちで期限を使い切らないため）。
	// 3. 有効化。受け付けられなければ再送せずに失敗させる。
	exec, err := sendWithOwnDeadline(t, svc, devices.ExecuteMdmCommandInput{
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
	exec, err = sendWithOwnDeadline(t, svc, devices.ExecuteMdmCommandInput{
		CommandType: devices.MdmCommandPlayLostModeSound, SerialNumbers: []string{serial},
	})
	logResult(t, "PLAY_LOST_MODE_SOUND", err)
	logMdmExecution(t, "PLAY_LOST_MODE_SOUND response", exec)
	if classifyMdmSend(exec, err) == sendAccepted {
		waitMdmCommand(t, svc, "PLAY_LOST_MODE_SOUND", exec.ID)
	}

	// 5. 解除。確認できなければ後始末がもう一度送る。
	exec, err = sendWithOwnDeadline(t, svc, devices.ExecuteMdmCommandInput{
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
// 4 段目: 破壊的なコマンド（使い捨ての iPhone 1 台、Req 8）
// 対象端末はシリアルと IMEI の両方で照合する。IMEI の照合は Req 8.5 / 8.10 / 8.19 / 8.20。

// matchIMEI は、want（環境変数の値）が got（端末の詳細の IMEI）のどれかと一致するかを返す。
// 両方から空白を除いて比べる。want が数字 15 桁でない、got が空、got に数字 15 桁でない値がある場合はエラー。
// エラーの文言には理由と件数だけを書き、IMEI の値を入れない。
func matchIMEI(want string, got []string) (bool, error) {
	w, ok := normalizeIMEI(want)
	if !ok {
		return false, fmt.Errorf("%s is not %d digits after removing white space", envDestructiveIMEI, imeiDigits)
	}
	if len(got) == 0 {
		return false, errors.New("the device details have no IMEI")
	}
	matched := false
	for i, v := range got {
		g, ok := normalizeIMEI(v)
		if !ok {
			return false, fmt.Errorf("IMEI %d of %d in the device details is not %d digits", i+1, len(got), imeiDigits)
		}
		matched = matched || g == w
	}
	return matched, nil
}

// normalizeIMEI は空白（unicode.IsSpace）を除いた値と、それが半角数字 15 桁かを返す。
func normalizeIMEI(s string) (string, bool) {
	var b strings.Builder
	for _, r := range s {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	v := b.String()
	if len(v) != imeiDigits {
		return v, false
	}
	for i := 0; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' {
			return v, false
		}
	}
	return v, true
}

// destructiveConfig は 4 段目の環境変数を読む。不正な値なら送らずにテストを失敗させる（Req 8.3 / 8.4 / 8.19）。
// 返す imei は空白を除いた値。IMEI の値は失敗の文面に出さない（Req 8.20）。
func destructiveConfig(t *testing.T) (kind, serial, imei string) {
	t.Helper()
	kind = os.Getenv(envDestructive)
	if kind != devices.MdmCommandClearPasscode && kind != devices.MdmCommandEraseDevice {
		t.Fatalf("%s=%q: set %s or %s; not sending", envDestructive, kind, devices.MdmCommandClearPasscode, devices.MdmCommandEraseDevice)
	}
	serial = os.Getenv(envDestructiveSerial)
	if serial == "" || strings.Contains(serial, ",") || strings.ContainsFunc(serial, unicode.IsSpace) {
		t.Fatalf("%s=%q: set exactly one serial number without commas or white space; not sending", envDestructiveSerial, serial)
	}
	imei, ok := normalizeIMEI(os.Getenv(envDestructiveIMEI))
	if !ok {
		t.Fatalf("%s is not %d digits after removing white space (copy it from Settings > General > About on the device); not sending", envDestructiveIMEI, imeiDigits)
	}
	return kind, serial, imei
}

// mdmDeviceState は、4 段目の送信前の確認と前後の記録に使う端末の情報。
type mdmDeviceState struct {
	serial    string
	list      []devices.MdmDevice
	listErr   error
	detail    *devices.MdmDeviceDetail
	detailErr error
	lock      *devices.ActivationLockStatus
	lockErr   error
}

// fetchMdmDeviceState は、シリアルで絞り込んだ一覧・詳細・アクティベーションロックの状態を読む。
func fetchMdmDeviceState(ctx context.Context, svc *devices.Service, serial string) mdmDeviceState {
	st := mdmDeviceState{serial: serial}
	st.list, st.listErr = svc.ListMdmDevicesFiltered(ctx, devices.MdmDeviceFilter{SerialNumbers: []string{serial}}, nil)
	st.detail, st.detailErr = svc.MdmDeviceDetails(ctx, serial)
	st.lock, st.lockErr = svc.ActivationLockStatus(ctx, serial)
	return st
}

// log は端末の情報を項目を指定して記録する（成否は判定しない）。構造体を丸ごと出すと IMEI も出るので、
// IMEI は件数と、imei が空でなければ一致したかだけを出す（Req 8.14 / 8.20 / 8.21）。
func (st mdmDeviceState) log(t *testing.T, label, imei string) {
	t.Helper()
	if st.listErr != nil {
		logResult(t, label+": ListMdmDevicesFiltered", st.listErr)
	} else {
		t.Logf("%s: the list filtered by %s has %d device(s)", label, st.serial, len(st.list))
		for _, d := range st.list {
			a := d.Attributes
			t.Logf("%s: list serialNumber=%s deviceName=%q productFamily=%s model=%s", label, a.SerialNumber, a.DeviceName, a.ProductFamily, a.Model)
		}
	}
	if st.detailErr != nil {
		logResult(t, label+": MdmDeviceDetails", st.detailErr)
	} else {
		a := st.detail.Attributes
		t.Logf("%s: details serialNumber=%s deviceName=%q isSupervised=%v lostModeStatus=%q deviceEraseStatus=%q deviceLockStatus=%q lastEnrollment=%s lastCheckInDateTime=%s imeiCount=%d",
			label, a.SerialNumber, a.DeviceName, a.IsSupervised, a.LostModeStatus, a.DeviceEraseStatus, a.DeviceLockStatus, a.LastEnrollment, a.LastCheckInDateTime, len(a.IMEI))
		if imei == "" {
			t.Logf("%s: IMEI not compared (%s is not set)", label, envDestructiveIMEI)
		} else if matched, err := matchIMEI(imei, a.IMEI); err != nil {
			t.Logf("%s: IMEI not compared: %v", label, err)
		} else {
			t.Logf("%s: %s matched one of the device's IMEI(s): %v", label, envDestructiveIMEI, matched)
		}
	}
	if st.lockErr != nil {
		logResult(t, label+": ActivationLockStatus", st.lockErr)
	} else {
		t.Logf("%s: activation lock isLocked=%v lockType=%q", label, st.lock.Attributes.IsLocked, st.lock.Attributes.LockType)
	}
}

// logDetailsNotFound は、詳細が 404 のときに一覧の件数と合わせて記録する（記録のみ）。
// ✅ demo 2026-12-15: 消去の後、一覧（シリアルで絞り込み）には端末が残り、詳細だけが 404 になった。
func logDetailsNotFound(t *testing.T, st mdmDeviceState) {
	t.Helper()
	if !applebusiness.IsNotFound(st.detailErr) {
		return
	}
	if st.listErr != nil {
		t.Logf("the details of %s are 404 and the list could not be read (record only)", st.serial)
		return
	}
	t.Logf("the details of %s are 404; the list filtered by it has %d device(s) (record only)", st.serial, len(st.list))
}

// checkDestructiveTarget は、破壊的なコマンドの送信の直前に、その時点の端末の情報で確認 2〜7 を行う
// （Req 8.5–8.11。確認 1 は sendLiveCommand）。1 つでも満たさないか、取得がエラー（403 を含む）なら、
// 送らずにテストを失敗させる（Skip にしない: 打ち間違いを、成功に見える Skip で見逃さないため）。
// 端末名は記録だけで、判定に使わない。
func checkDestructiveTarget(ctx context.Context, t *testing.T, svc *devices.Service, serial, imei string) {
	t.Helper()
	cctx, cancel := context.WithTimeout(ctx, deviceReadWait)
	defer cancel()
	st := fetchMdmDeviceState(cctx, svc, serial)
	st.log(t, "before", imei)
	fail := func(format string, args ...any) {
		t.Helper()
		t.Fatalf("not sending: "+format, args...)
	}
	// 確認 2: 一覧と詳細が、指定のシリアルの 1 台を指す。
	if st.listErr != nil {
		fail("ListMdmDevicesFiltered(%s): %v", serial, st.listErr)
	}
	if len(st.list) != 1 || st.list[0].Attributes.SerialNumber != serial {
		fail("the list filtered by %s has %d device(s), want exactly that device", serial, len(st.list))
	}
	if st.detailErr != nil {
		fail("MdmDeviceDetails(%s): %v", serial, st.detailErr)
	}
	a := st.detail.Attributes
	if a.SerialNumber != serial {
		fail("the details have serial number %q, want %s", a.SerialNumber, serial)
	}
	if st.lockErr != nil {
		fail("ActivationLockStatus(%s): %v", serial, st.lockErr)
	}
	// 確認 3: 端末の画面から書き写した IMEI が、詳細の IMEI のどれかと一致する。
	matched, err := matchIMEI(imei, a.IMEI)
	if err != nil {
		fail("%v", err)
	}
	if !matched {
		fail("%s matches none of the %d IMEI(s) in the device details", envDestructiveIMEI, len(a.IMEI))
	}
	// 確認 4〜7。
	if !a.IsSupervised {
		fail("%s is not supervised", serial)
	}
	if a.LostModeStatus != devices.LostModeDisabled {
		fail("%s has lostModeStatus %q, want %s", serial, a.LostModeStatus, devices.LostModeDisabled)
	}
	if pf := st.list[0].Attributes.ProductFamily; pf != devices.MdmDeviceProductFamilyIPhone {
		fail("%s has productFamily %q, want %s", serial, pf, devices.MdmDeviceProductFamilyIPhone)
	}
	if st.lock.Attributes.LockType == devices.ActivationLockTypeUser {
		fail("%s is Activation Locked to a personal Apple Account (lockType %s)", serial, devices.ActivationLockTypeUser)
	}
	t.Logf("checks 1-7 passed for %s", serial)
}

// observeExecution は、interval ごとに実行状態を取得し、statusSummary が変わるたびに記録する（Req 8.13。記録のみ）。
// 推移を残すため PollMdmCommandExecution は使わない。終える条件は SDK の待機と同じ（error が空でない、
// または pending が 0）で、期限切れも記録だけにする。最後に端末ごとの状態を記録する。
func observeExecution(t *testing.T, svc *devices.Service, id string, interval, timeout time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	start := time.Now()
	var last *devices.MdmCommandExecution
	prev := ""
loop:
	for {
		exec, err := svc.GetMdmCommandExecution(ctx, id)
		if err != nil {
			logResult(t, "GetMdmCommandExecution", err)
			if ctx.Err() != nil { // 取得の途中（429 の待ちを含む）で期限が来た
				t.Logf("stopped observing after %v (record only)", timeout)
			}
			break
		}
		last = exec
		a := exec.Attributes
		if cur := fmt.Sprintf("statusSummary %s error=%q", summaryString(a.StatusSummary), a.Error); cur != prev {
			t.Logf("+%v %s", time.Since(start).Round(time.Second), cur)
			prev = cur
		}
		if a.Error != "" || (a.StatusSummary != nil && a.StatusSummary.Pending == 0) {
			break
		}
		select {
		case <-ctx.Done():
			t.Logf("stopped observing after %v (record only)", timeout)
			break loop
		case <-ticker.C:
		}
	}
	logMdmExecution(t, "final state", last)
}

// deviceStateLine は、推移の記録に使う端末の状態を 1 行にする。IMEI は含めない（Req 8.20）。
// 詳細が 404 のときは、一覧（シリアルで絞り込み）の件数を添える（✅ demo 2026-12-15: 消去の後、詳細だけが 404 になった）。
func deviceStateLine(d *devices.MdmDeviceDetail, detailErr error, listCount int, listErr error) string {
	var ae *applebusiness.APIError
	switch {
	case detailErr == nil && d != nil:
		a := d.Attributes
		return fmt.Sprintf("details deviceEraseStatus=%s deviceLockStatus=%s lostModeStatus=%s lastEnrollment=%s lastCheckInDateTime=%s osVersion=%s",
			a.DeviceEraseStatus, a.DeviceLockStatus, a.LostModeStatus, a.LastEnrollment, a.LastCheckInDateTime, a.OSVersion)
	case applebusiness.IsNotFound(detailErr) && listErr != nil:
		return "details=404 list=error"
	case applebusiness.IsNotFound(detailErr):
		return fmt.Sprintf("details=404 list=%d", listCount)
	case errors.As(detailErr, &ae):
		if len(ae.Errors) > 0 && ae.Errors[0].Code != "" {
			return fmt.Sprintf("details error: status=%d code=%s", ae.StatusCode, ae.Errors[0].Code)
		}
		return fmt.Sprintf("details error: status=%d", ae.StatusCode)
	default:
		return fmt.Sprintf("details error: %v", detailErr)
	}
}

// reenrolled は、詳細が読めて、lastEnrollment が送信前の値（before）から変わったかを返す。
func reenrolled(before string, d *devices.MdmDeviceDetail) bool {
	return before != "" && d != nil && d.Attributes.LastEnrollment != "" && d.Attributes.LastEnrollment != before
}

// parseWatchDuration は AXM_LIVETEST_DESTRUCTIVE_WATCH の値を読む。空なら 0（記録しない）。
// 単位の無い値・0 以下・maxWatch を超える値はエラー。
func parseWatchDuration(v string) (time.Duration, error) {
	if v == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s=%q: %w", envDestructiveWatch, v, err)
	}
	if d <= 0 || d > maxWatch {
		return 0, fmt.Errorf("%s=%q: want a duration in (0, %v]", envDestructiveWatch, v, maxWatch)
	}
	return d, nil
}

// readStateLine は、実行（execID が空でなければ）と端末の状態を 1 回読み、1 行にする。詳細が読めればそれも返す。
func readStateLine(ctx context.Context, svc *devices.Service, serial, execID string) (string, *devices.MdmDeviceDetail) {
	var parts []string
	if execID != "" {
		exec, err := svc.GetMdmCommandExecution(ctx, execID)
		if err != nil {
			parts = append(parts, fmt.Sprintf("execution error: %v", err))
		} else {
			a := exec.Attributes
			line := "execution " + summaryString(a.StatusSummary)
			for _, d := range a.PerDeviceStatus {
				line += fmt.Sprintf(" status=%s respondedAtDateTime=%s", d.Status, d.RespondedAtDateTime)
			}
			if a.Error != "" {
				line += fmt.Sprintf(" error=%q", a.Error)
			}
			parts = append(parts, line)
		}
	}
	d, derr := svc.MdmDeviceDetails(ctx, serial)
	n, lerr := 0, error(nil)
	if applebusiness.IsNotFound(derr) {
		var list []devices.MdmDevice
		list, lerr = svc.ListMdmDevicesFiltered(ctx, devices.MdmDeviceFilter{SerialNumbers: []string{serial}}, nil)
		n = len(list)
	}
	parts = append(parts, deviceStateLine(d, derr, n, lerr))
	if derr != nil {
		d = nil
	}
	return strings.Join(parts, " | "), d
}

// readLastEnrollment は、送信前の詳細の lastEnrollment を読む。読めなければ送らずに失敗させる
// （送信の直前の確認でも詳細を読むので、ここで読めない端末には送らない）。
func readLastEnrollment(ctx context.Context, t *testing.T, svc *devices.Service, serial string) string {
	t.Helper()
	cctx, cancel := context.WithTimeout(ctx, deviceReadWait)
	defer cancel()
	d, err := svc.MdmDeviceDetails(cctx, serial)
	if err != nil {
		t.Fatalf("not sending: MdmDeviceDetails(%s): %v", serial, err)
	}
	t.Logf("before: lastEnrollment=%s", d.Attributes.LastEnrollment)
	return d.Attributes.LastEnrollment
}

// watchDeviceState は、interval ごとに実行と端末の状態を読み、変わったときだけ経過時間つきで記録する（記録のみ）。
// done が true を返すか、timeout が来たら終える。
func watchDeviceState(t *testing.T, svc *devices.Service, serial, execID string, interval, timeout time.Duration, done func(*devices.MdmDeviceDetail) bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	start, prev := time.Now(), ""
	for {
		line, d := readStateLine(ctx, svc, serial, execID)
		if ctx.Err() != nil {
			t.Logf("+%v stopped watching after %v (record only)", time.Since(start).Round(time.Second), timeout)
			return
		}
		if line != prev {
			t.Logf("+%v %s", time.Since(start).Round(time.Second), line)
			prev = line
		}
		if done(d) {
			t.Logf("+%v the watch ended: the condition was met", time.Since(start).Round(time.Second))
			return
		}
		select {
		case <-ctx.Done():
			t.Logf("+%v stopped watching after %v (record only)", time.Since(start).Round(time.Second), timeout)
			return
		case <-ticker.C:
		}
	}
}

// TestMdmCommand_Destructive は、使い捨ての iPhone 1 台に CLEAR_PASSCODE か ERASE_DEVICE を 1 回だけ送る（Req 8）。
// 応答・statusSummary の推移・端末ごとの状態・前後の端末の情報は記録だけで、成否を判定しない。
// 受け付けられたか不明なときは、再送せずに失敗させる（Req 8.18）。後始末は無い（取り消す操作が無い）。
func TestMdmCommand_Destructive(t *testing.T) {
	if os.Getenv(envMdmCommands) != "1" || os.Getenv(envDestructive) == "" {
		t.Skipf("set %s=1 and %s to send a destructive command", envMdmCommands, envDestructive)
	}
	kind, serial, imei := destructiveConfig(t)
	svc := devices.New(mustClient(t))

	in := devices.ExecuteMdmCommandInput{CommandType: kind, SerialNumbers: []string{serial}}
	if kind == devices.MdmCommandEraseDevice {
		// 既定値が文書化されていないので両方を明示する（Req 8.12）。
		preserveDataPlan, disallowProximitySetup := true, true
		in.Params = &devices.MdmCommandParams{PreserveDataPlan: &preserveDataPlan, DisallowProximitySetup: &disallowProximitySetup}
	}

	// 送信前の lastEnrollment の読み取りと送信の直前の確認（checkDestructiveTarget）は、それぞれ deviceReadWait で
	// 打ち切るので、送信には少なくとも lostModeWait が残る。
	ctx, cancel := context.WithTimeout(context.Background(), 2*deviceReadWait+lostModeWait)
	defer cancel()
	// 再登録の判定に使う送信前の lastEnrollment は、送る前に読む。送信の後に初めて読めた値を使うと、
	// 詳細がすぐに 404 になった場合に再登録の後の値になり、判定が成り立たない（✅ demo 2026-12-15 の 2 回目）。
	enrollmentBefore := ""
	if kind == devices.MdmCommandEraseDevice {
		enrollmentBefore = readLastEnrollment(ctx, t, svc, serial)
	}
	exec, err := sendLiveCommand(ctx, t, svc, in) // 送信の直前に checkDestructiveTarget を通る
	logResult(t, kind, err)
	logMdmExecution(t, kind+" response", exec)
	switch out := classifyMdmSend(exec, err); out {
	case sendNotAccepted:
		t.Logf("%s was not accepted (record only)", kind)
		return
	case sendUnknown:
		t.Errorf("whether %s was accepted is unknown. Do not send it again: first check the device with TestMdmCommand_DestructiveFollowUp", kind)
	}
	switch {
	case exec == nil || exec.ID == "":
	case kind == devices.MdmCommandEraseDevice:
		// 消去の実行は応答済みにならない（✅ demo 2026-12-15）。端末の状態の推移を、再登録まで記録する（#76）。
		watchDeviceState(t, svc, serial, exec.ID, eraseWatchInterval, eraseWatchWait, func(d *devices.MdmDeviceDetail) bool {
			return reenrolled(enrollmentBefore, d)
		})
	default:
		observeExecution(t, svc, exec.ID, observeInterval, clearPasscodeWait)
	}

	// 送信後の端末の情報（記録のみ）。消去の後は、人が設定アシスタントを進めるまで待たない。
	actx, acancel := context.WithTimeout(context.Background(), deviceReadWait)
	defer acancel()
	after := fetchMdmDeviceState(actx, svc, serial)
	after.log(t, "after", imei)
	logDetailsNotFound(t, after)
}

// TestMdmCommand_DestructiveFollowUp は、コマンドを送らずに 4 段目の端末の情報を記録する（Req 8.15 / 8.21）。
// 用途は、実行前の準備の確認と、消去後の再登録の確認。IMEI の環境変数があれば一致したかも記録し、無くても動く。
func TestMdmCommand_DestructiveFollowUp(t *testing.T) {
	serial := os.Getenv(envDestructiveSerial)
	if serial == "" || os.Getenv(envDestructive) != "" {
		t.Skipf("set only %s (and optionally %s) to read the device without sending", envDestructiveSerial, envDestructiveIMEI)
	}
	svc := devices.New(mustClient(t))
	ctx, cancel := context.WithTimeout(context.Background(), deviceReadWait)
	defer cancel()
	watch, err := parseWatchDuration(os.Getenv(envDestructiveWatch))
	if err != nil {
		t.Fatal(err)
	}
	st := fetchMdmDeviceState(ctx, svc, serial)
	st.log(t, "follow-up", os.Getenv(envDestructiveIMEI))
	logDetailsNotFound(t, st)
	if watch > 0 {
		// 読み取りだけで推移を記録する。詳細が読めたら終える（消去の後、詳細が戻る時点を確かめるため。#76）。
		watchDeviceState(t, svc, serial, "", eraseWatchInterval, watch, func(d *devices.MdmDeviceDetail) bool { return d != nil })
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

func TestMatchIMEI(t *testing.T) {
	// IMEI はすべて架空の値。
	const (
		imeiA = "000000000000001"
		imeiB = "000000000000002"
	)
	cases := map[string]struct {
		want      string
		got       []string
		wantMatch bool
		wantErr   bool
	}{
		"1 件と一致するとき true":              {imeiA, []string{imeiA}, true, false},
		"2 件目と一致するとき true":             {imeiB, []string{imeiA, imeiB}, true, false},
		"画面の表示どおり空白が入っていても一致するとき true": {"00 000000 000000 1", []string{imeiA}, true, false},
		"タブ・改行・NBSP を除いて一致するとき true":   {"\t000000 000000001\n", []string{" " + imeiA}, true, false},
		"どれとも一致しないとき false":            {imeiB, []string{imeiA}, false, false},
		"want が空のときエラー":                {"", []string{imeiA}, false, true},
		"want が空白だけのときエラー":             {" \t ", []string{imeiA}, false, true},
		"want が 14 桁のときエラー":            {imeiA[:14], []string{imeiA}, false, true},
		"want が 16 桁のときエラー":            {imeiA + "0", []string{imeiA}, false, true},
		"want に数字以外を含むときエラー":           {"00000000000000X", []string{imeiA}, false, true},
		"want に全角数字を含むときエラー":           {"00000000000000１", []string{imeiA}, false, true},
		"got が nil のときエラー":             {imeiA, nil, false, true},
		"got が 0 件のときエラー":              {imeiA, []string{}, false, true},
		"got に 15 桁でない値を含むときエラー":       {imeiA, []string{imeiA, "12345"}, false, true},
		"got に空文字列を含むときエラー":            {imeiA, []string{"", imeiA}, false, true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			matched, err := matchIMEI(c.want, c.got)
			// Assert
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if matched != c.wantMatch {
				t.Errorf("matched = %v, want %v", matched, c.wantMatch)
			}
		})
	}
}

func TestDeviceStateLine(t *testing.T) {
	detail := &devices.MdmDeviceDetail{Attributes: devices.MdmDeviceDetailAttributes{
		DeviceEraseStatus: "NOT_ERASED", DeviceLockStatus: "UNLOCKED", LostModeStatus: "DISABLED",
		LastEnrollment: "2026-10-04T10:20:17Z", LastCheckInDateTime: "2026-12-15T09:55:21Z", OSVersion: "26.6.1",
		IMEI: []string{"000000000000001"},
	}}
	notFound := &applebusiness.APIError{StatusCode: 404, Errors: []applebusiness.ErrorObject{{Code: "NOT_FOUND"}}}
	cases := map[string]struct {
		d         *devices.MdmDeviceDetail
		detailErr error
		listCount int
		listErr   error
		want      string
	}{
		"詳細が読めたとき状態の項目を並べる": {detail, nil, 0, nil,
			"details deviceEraseStatus=NOT_ERASED deviceLockStatus=UNLOCKED lostModeStatus=DISABLED lastEnrollment=2026-10-04T10:20:17Z lastCheckInDateTime=2026-12-15T09:55:21Z osVersion=26.6.1"},
		"詳細が 404 のとき一覧の件数を添える": {nil, notFound, 1, nil, "details=404 list=1"},
		"詳細が 404 で一覧も読めないとき":   {nil, notFound, 0, errors.New("boom"), "details=404 list=error"},
		"詳細がほかのエラーのときエラーを書く":   {nil, &applebusiness.APIError{StatusCode: 403}, 0, nil, "details error: status=403"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			got := deviceStateLine(c.d, c.detailErr, c.listCount, c.listErr)
			// Assert
			if got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestDeviceStateLine_OmitsIMEI(t *testing.T) {
	// Arrange (8.20)
	const imei = "000000000000001"
	d := &devices.MdmDeviceDetail{Attributes: devices.MdmDeviceDetailAttributes{IMEI: []string{imei}}}
	// Act
	got := deviceStateLine(d, nil, 0, nil)
	// Assert
	if strings.Contains(got, imei) {
		t.Errorf("line %q contains the IMEI", got)
	}
}

func TestReenrolled(t *testing.T) {
	const before = "2026-10-04T10:20:17Z"
	withEnrollment := func(v string) *devices.MdmDeviceDetail {
		return &devices.MdmDeviceDetail{Attributes: devices.MdmDeviceDetailAttributes{LastEnrollment: v}}
	}
	cases := map[string]struct {
		before string
		d      *devices.MdmDeviceDetail
		want   bool
	}{
		"lastEnrollment が変わったとき true":    {before, withEnrollment("2026-12-15T10:30:00Z"), true},
		"lastEnrollment が同じとき false":     {before, withEnrollment(before), false},
		"詳細が無い（404）とき false":             {before, nil, false},
		"新しい lastEnrollment が空のとき false": {before, withEnrollment(""), false},
		"送信前の値が分からないとき false":            {"", withEnrollment("2026-12-15T10:30:00Z"), false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act / Assert
			if got := reenrolled(c.before, c.d); got != c.want {
				t.Errorf("reenrolled = %v, want %v", got, c.want)
			}
		})
	}
}

func TestParseWatchDuration(t *testing.T) {
	cases := map[string]struct {
		in      string
		want    time.Duration
		wantErr bool
	}{
		"空のとき 0（記録しない）": {"", 0, false},
		"30m のとき 30 分":  {"30m", 30 * time.Minute, false},
		"単位が無いときエラー":    {"30", 0, true},
		"0 以下のときエラー":    {"0s", 0, true},
		"上限を超えるときエラー":   {"3h", 0, true},
		"解釈できない値のときエラー": {"soon", 0, true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			got, err := parseWatchDuration(c.in)
			// Assert
			if (err != nil) != c.wantErr || got != c.want {
				t.Errorf("parseWatchDuration(%q) = %v, %v; want %v, wantErr %v", c.in, got, err, c.want, c.wantErr)
			}
		})
	}
}

func TestMatchIMEI_ErrorOmitsValues(t *testing.T) {
	// Arrange (8.20): どのエラーの文言にも、want と got の値（空白を除く前後とも）が出ない。
	cases := map[string]struct {
		want string
		got  []string
	}{
		"want の形式が不正": {"98765432109876", []string{"111111111111111"}},
		"got の形式が不正":  {"111111111111111", []string{"222222222222222", "98765432"}},
		"got が 0 件":   {"111111111111111", nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			// Act
			_, err := matchIMEI(c.want, c.got)
			// Assert
			if err == nil {
				t.Fatal("err = nil, want an error")
			}
			for _, v := range append([]string{c.want}, c.got...) {
				if strings.Contains(err.Error(), v) {
					t.Errorf("error %q contains the value %q", err.Error(), v)
				}
			}
		})
	}
}

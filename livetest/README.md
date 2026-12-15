# livetest — 実テナントに対する応答期待の網羅検証

Apple Business API の応答（成功・エラーコード）を、実テナントに対して確認する検証テストです。
`//go:build livetest` タグが付いているため、通常の `go build ./...` / `go test ./...` / CI からは
除外され、ネットワークにも触れません。

## 実行

```bash
export AXM_CLIENT_ID="BUSINESSAPI.xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
export AXM_KEY_ID="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
export AXM_PRIVATE_KEY_PATH="$HOME/.config/apple-business/<tenant>/private-key.pem"
# 任意: AXM_TEAM_ID / AXM_SCOPE / AXM_BASE_URL / AXM_TOKEN_URL

go test -tags livetest ./livetest -v
```

`AXM_CLIENT_ID` が未設定なら、各テストは `t.Skip` で自動的にスキップします。

## ⚠️ 実組織への書き込み

読み取りに加えて、テスト用の **Configuration / Blueprint / MDM サーバ / Webhook を作成・削除**します。
後始末は `t.Cleanup` で必ず行いますが、実行は影響の少ないテナント（例: 検証用）で行ってください。
デバイスへの割り当てや、既存リソースの変更はしません。トークン・秘密鍵は出力しません。
デバイス管理コマンド（API 2.9）は、下の「[デバイス管理コマンド](#デバイス管理コマンドapi-29)」の環境変数を設定したときだけ送ります。

## 検証内容

| テスト | 確認する応答 |
|---|---|
| `TestAuth_AccessTokenSucceeds` | トークン取得が成功する |
| `TestReads_SucceedOrPermission403` | 各読み取り（devices / orgDevices の絞り込み（API 2.7。`filter[status]` / `filter[serialNumber]`（1 値・カンマ区切り 2 値） / `filter[productFamily]`（同じ・別のファミリ） / `filter[addedToOrgDateTime][GTE]`（1 台目の日時・10 年後で 0 台）で返った端末が条件を満たすこと） / activationLockStatus（API 2.5、観測値を記録） / mdmServers / mdmDevices / mdmDevices の絞り込み（API 2.9。`filter[serialNumber]` に `IncludeInstalledAppCount` を付けても他の属性が欠けないこと、`filter[productFamily]`（別のファミリ）・`filter[deviceCapacity]`（1 台目自身を含む）・`filter[lastCheckIn][GTE]`（10 年後で 0 台）で返った端末が条件を満たすこと） / `MdmDeviceDetailsWithInstalledApps`（API 2.9。既定の詳細と同じ属性が返ること） / users / userGroups / orgunits / apps / packages / configurations / blueprints / auditEvents（終了日時をゼロ値にした `ListRange`、`filter[type]` に API 2.6 の新種別を渡す読み取りを含む））が成功する（権限 403 はログのみ） |
| `TestGet_BogusID_IsNotFound` | 存在しない id の取得が 404（`IsNotFound`）。configurations / blueprints / activationLockStatus（存在しないシリアル） |
| `TestBlueprintCreate_Validation` | メンバー無しの作成 → 409 `MISSING_MEMBERS`／リソース無しの作成 → 409 `MISSING_RESOURCES` |
| `TestBlueprintRelationships` | `AddTo`/`RemoveFrom`(apps) 成功、`Replace`(apps / configurations) → 403 `FORBIDDEN_ERROR`（REPLACE 非対応）。`Replace`(orgDevices / packages) は結果を記録のみ |
| `TestMdmServer_CertAlgorithm` | EC 証明書 → 400 `PARAMETER_ERROR.INVALID`、RSA 証明書 → Create/Get/Update/Delete 成功 |
| `TestWebhook_Lifecycle` | Webhook（API 2.8）の作成 → 取得 → 更新 → ping → 配信一覧 → 再配信 → 削除（削除後の取得は 404）。URL は名前解決できない `.invalid` ドメインで、通知は外部に届かない。配信の状態と、作成・更新・削除の監査イベントの `eventData` は記録のみ。ping のイベントの `payload` が `webhooks.ParseNotification` で読めることも確認する |
| `TestMdmCommandExecution_BogusID_IsNotFound` | 存在しない実行 ID の取得が 404（`IsNotFound`）。コマンドは送らない |
| `TestMdmCommand_UnknownSerial` | `AXM_LIVETEST_MDM_COMMANDS=1` のときだけ。組織に無いシリアル（`ZZLIVETEST00`、送る前に 404 を確認）宛ての `PLAY_LOST_MODE_SOUND` の応答と、2 分間の `statusSummary` を記録する（記録のみ） |
| `TestMdmCommand_LostModeCycle` | `AXM_LIVETEST_MDM_COMMANDS=1` と `AXM_LIVETEST_LOST_MODE_SERIAL` のときだけ。紛失モードの有効化 → 音 → 解除を、各段階で端末の応答を待って行う |
| `TestMdmCommand_RecoverLostMode` | `AXM_LIVETEST_MDM_COMMANDS=1` と `AXM_LIVETEST_LOST_MODE_RECOVER` のときだけ。紛失モードの解除だけを送る（復旧用） |
| `TestMdmCommand_Destructive` | 4 段目。使い捨ての iPhone 1 台に `CLEAR_PASSCODE` か `ERASE_DEVICE` を 1 回送る。応答と前後の端末の情報は記録のみ |
| `TestMdmCommand_DestructiveFollowUp` | 4 段目の端末の情報を、コマンドを送らずに記録する（準備の確認・消去後の確認） |
| `TestClassifyMdmSend` / `TestMatchIMEI` | 認証情報なしで動く。送信の結果の判定と、IMEI の照合の表 |

「記録のみ」の項目（メンバー系関連への REPLACE、packages への REPLACE、mdmDevices の `filter[isSupervised]` の true / false と `filter[model]` にモデル識別子を渡したときの件数）は、Apple の挙動が未確認のため
`t.Logf` で観測結果を出すだけで、成否は判定しません（`-v` で確認）。


## デバイス管理コマンド（API 2.9）

デバイス管理コマンドは実際の端末に作用します。`AXM_*` だけでは 1 段目（読み取り）しか動かず、コマンドは送りません。
段ごとに環境変数を足して有効にします。どの段も、実行する前にテナントの管理者の許可を取ってください。

| 段 | 環境変数 | 動くテスト | 送るコマンド |
|---|---|---|---|
| 1 | （`AXM_*` のみ） | `TestMdmCommandExecution_BogusID_IsNotFound` | なし |
| 2 | `AXM_LIVETEST_MDM_COMMANDS=1` | `TestMdmCommand_UnknownSerial` | 組織に無いシリアル宛ての `PLAY_LOST_MODE_SOUND` |
| 3 | 上に加えて `AXM_LIVETEST_LOST_MODE_SERIAL=<シリアル>` | `TestMdmCommand_LostModeCycle` | その端末へ `ENABLE_LOST_MODE` → `PLAY_LOST_MODE_SOUND` → `DISABLE_LOST_MODE` |
| 3 の復旧 | `AXM_LIVETEST_MDM_COMMANDS=1` と `AXM_LIVETEST_LOST_MODE_RECOVER=<シリアル>` | `TestMdmCommand_RecoverLostMode` | その端末へ `DISABLE_LOST_MODE` だけ |
| 4 | 下の「4 段目」 | `TestMdmCommand_Destructive` | 使い捨ての iPhone 1 台へ `CLEAR_PASSCODE` か `ERASE_DEVICE` |

テストから送れる種別は、上の表のものだけです（`DEVICE_LOCK` などの Mac 向けのコマンドは送りません）。

### 3 段目: 紛失モード

- 端末は、監視下で、最近チェックインしたものを選びます。チェックインしていない端末は応答せず、待機が期限（各段階 5 分）で切れます。
  監視下でない端末と、既に紛失モードの端末では、何も送らずに Skip します。
- 各段階で、送信（429 の再送を含む）と端末の応答の待ちに、それぞれ最大 5 分かかります。後始末にも最大 5 分かかるので、
  `-timeout 45m` を付けます（超えると後始末が動きません）。

```bash
AXM_LIVETEST_MDM_COMMANDS=1 AXM_LIVETEST_LOST_MODE_SERIAL=<シリアル> \
  go test -tags livetest ./livetest -run 'TestMdmCommand_LostModeCycle$' -timeout 45m -v
```

- 解除の後始末は、有効化を送る前に登録されます。解除を確認できないままテストが終わると、後始末が解除を送ります。
  送らないのは、解除を確認できたときと、有効化が受け付けられなかったと確定したとき（4xx、または受付 0 件・拒否 1 件）だけです。
- 後始末でも解除を確認できなかったときは、ログに復旧のコマンドが出ます。
- **Ctrl-C などでの強制終了と、`-timeout` の超過では、後始末は動きません。** 端末が紛失モードのまま残ったら、次で解除します。

```bash
AXM_LIVETEST_MDM_COMMANDS=1 AXM_LIVETEST_LOST_MODE_RECOVER=<シリアル> \
  go test -tags livetest ./livetest -run 'TestMdmCommand_RecoverLostMode$' -v
```

### 4 段目: 破壊的なコマンド（使い捨ての iPhone 1 台）

`CLEAR_PASSCODE` は端末のパスコードを外し、`ERASE_DEVICE` は端末の全コンテンツと設定を消します。どちらも取り消せません。
消えて困らない iPhone 1 台だけで、**1 回の実行ごとに**許可を取ってから行ってください。

| 環境変数 | 値 |
|---|---|
| `AXM_LIVETEST_MDM_COMMANDS` | `1` |
| `AXM_LIVETEST_DESTRUCTIVE` | `CLEAR_PASSCODE` または `ERASE_DEVICE`（この実行で送る 1 種類。ほかの値は送らずに失敗） |
| `AXM_LIVETEST_DESTRUCTIVE_SERIAL` | 対象端末のシリアル 1 つ（空・`,` や空白を含む値は送らずに失敗） |
| `AXM_LIVETEST_DESTRUCTIVE_IMEI` | 対象端末の IMEI（下の「IMEI の書き写し」。空白を除いて数字 15 桁でなければ送らずに失敗） |
| `AXM_LIVETEST_DESTRUCTIVE_WATCH` | 読み取りのテスト（`TestMdmCommand_DestructiveFollowUp`）だけで使う。端末の状態の推移を記録する時間（例 `30m`、最大 `2h`）。詳細が読めたら早めに終える |

**端末の準備**

- 監視下で、Apple の組み込みのデバイス管理サービスに登録された iPhone を使う。
- パスコードを設定する（`CLEAR_PASSCODE` の前提）。
- 個人の Apple アカウントでサインインしない（「探す」のアクティベーションロックで、消去後に設定アシスタントで止まらないように）。
- 消えて困るデータを入れない。電源を入れて Wi-Fi につなぎ、チェックインできる状態にする。

**IMEI の書き写し**

- 消す iPhone を手に取り、「設定 > 一般 > 情報」の IMEI を書き写す。同じ画面のシリアルが、許可を取ったシリアルと同じことも見る。
- **API の出力から写さない。** シリアルを打ち間違えていても、その端末の IMEI と一致してしまい、照合の意味がなくなります。
- 画面の表示どおり空白が入っていてもかまいません（空白は除いて比べます）。
- IMEI が 2 つ表示されるときは、1 つ目を使います。API に両方が入っているとは限らないので、準備の確認で一致しなければ、もう一方を試します。
- シリアルと IMEI の実際の値を、リポジトリ・Issue・PR に書かないでください。テストのログにも IMEI の値は出ません（一致したかどうかと件数だけ）。

**送信前の確認**（`TestMdmCommand_Destructive` が送信の直前に毎回行う。1 つでも満たさなければ送らずに失敗）

1. 送信先が `AXM_LIVETEST_DESTRUCTIVE_SERIAL` の 1 台だけ
2. シリアルで絞り込んだ一覧が 1 件で、一覧と詳細のシリアルが一致する
3. `AXM_LIVETEST_DESTRUCTIVE_IMEI` が、端末の詳細の IMEI のどれかと一致する（端末名は見ない）
4. 監視下である
5. 紛失モードでない
6. iPhone である
7. 個人の Apple アカウントによるアクティベーションロックが掛かっていない

**手順**

1. 準備の確認（送信しない）: `AXM_LIVETEST_DESTRUCTIVE` は設定せずに実行し、IMEI の一致・監視下・ロックの種別をログで見る。

   ```bash
   AXM_LIVETEST_DESTRUCTIVE_SERIAL=<シリアル> AXM_LIVETEST_DESTRUCTIVE_IMEI='<IMEI>' \
     go test -tags livetest ./livetest -run 'TestMdmCommand_DestructiveFollowUp$' -v
   ```

2. `CLEAR_PASSCODE` を 1 回送り、端末でパスコードが外れたかを目で見て記録する。
   送信前の確認と送信に最大 10 分、応答の記録に最大 5 分、送信後の端末の情報の取得に最大 5 分かかるので、`-timeout 30m` を付けます。

   ```bash
   AXM_LIVETEST_MDM_COMMANDS=1 AXM_LIVETEST_DESTRUCTIVE=CLEAR_PASSCODE \
     AXM_LIVETEST_DESTRUCTIVE_SERIAL=<シリアル> AXM_LIVETEST_DESTRUCTIVE_IMEI='<IMEI>' \
     go test -tags livetest ./livetest -run 'TestMdmCommand_Destructive$' -timeout 30m -v
   ```

3. 改めて許可を取ってから、同じ形で `AXM_LIVETEST_DESTRUCTIVE=ERASE_DEVICE` を 1 回送る（`preserveDataPlan` と `disallowProximitySetup` は true で送ります）。
   送る前に詳細の `lastEnrollment` を読み、送信の後は 30 秒ごとに実行と端末の状態（詳細、詳細が 404 なら一覧の件数）を読んで、
   変わったときだけ経過時間つきで記録します。再登録（詳細が読めて `lastEnrollment` が送信前の値から変わる）か、40 分で終えます。
   全体で最大 1 時間かかるので、`-timeout 70m` を付けます。

- 4 つの環境変数は、上のように実行のコマンドの前にだけ付けます。`export` や設定ファイルに残さないでください。
  IMEI は消去しても変わらないので、消去して再登録した端末にも、確認 3 は一致します。
- 応答・`statusSummary` の推移・端末ごとの状態・送信前後の端末の情報は記録だけで、成否は判定しません（`-v` で見る）。
- `-run` の末尾の `$` を外さないでください。`TestMdmCommand_Destructive` で始まるほかのテストまで動きます。

**消去の後**

- 人が端末の設定アシスタントを進めます。
- Apple Business の画面で、端末が「承認待ち」になっていないかを見ます。承認待ちのあいだ、詳細は 404 のままです。承認すると、30 秒以内に詳細が戻りました。
  ✅ demo 2026-12-15: 1 回目の消去の後は承認待ちになり、2 回目と 3 回目はなりませんでした。どんなときに承認待ちになるかは分かっていません。
- ✅ demo 2026-12-15: `ERASE_DEVICE` の実行は、端末が消去されて再び管理下に入った後も `pending=1`（端末ごとの `status` は `PENDING`）のままでした。
  詳細は受け付けから 1 秒以内に 404 になり、再登録（約 4 分・約 8 分半・約 8 分）の後に戻りました。記録が 40 分の期限で終わっても、失敗ではありません。
- 再登録したかは、手順 1 と同じコマンドで確かめます（一覧に戻ったか、`lastEnrollment` が変わったか）。
  推移を待って記録するときは、`AXM_LIVETEST_DESTRUCTIVE_WATCH=30m` を付け、`-timeout` をそれより 10 分長くします（詳細が読めたら終えます）。
  ✅ demo 2026-12-15: 消去の直後から、一覧（シリアルで絞り込み）には端末が残り、詳細だけが 404 になりました。
- もう一度試すときは、パスコードを設定し直します。

**送信の結果が不明になったとき**（5xx、ネットワークエラー、応答を解析できない）

テストは再送せずに失敗します。コマンドが受け付けられている可能性があるので、もう一度送る前に、手順 1 のコマンドで端末の状態を確かめてください。

関連: [#44](https://github.com/hitoshiichikawa/apple-business-go/issues/44)

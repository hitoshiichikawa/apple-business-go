# Requirements Document

Issue: [#68](https://github.com/hitoshiichikawa/apple-business-go/issues/68)

## Introduction

Apple Business API 2.9（2026-12-08）で、Apple の組み込みデバイス管理サービスに登録された端末へ、
デバイス管理コマンドを送れるようになった（`POST /v1/mdmCommandExecutions`）。実行の状態は
`GET /v1/mdmCommandExecutions/{id}` で取得する。コマンドは 9 種類あり、端末の消去
（`ERASE_DEVICE`）のように取り消せないものを含む。

SDK の `devices` パッケージに、コマンドの実行・状態の取得・全端末の応答までの待機を追加する。
あわせて、破壊的なコマンドを誤って送らないための安全策（送信前の検証、再送しない方針、
doc コメントの警告、examples と livetest の範囲の限定）を定める。

livetest は 4 段に分ける。1〜3 段目（Req 6）は可逆なコマンドまで（ユーザー確認 2026-12-09）。
4 段目（Req 8）は、使い捨ての iPhone 1 台に限って `CLEAR_PASSCODE` と `ERASE_DEVICE` を送る
（ユーザーの決定 2026-12-09: 破壊的な操作を試す環境として iPhone 1 台を用意する。Mac は用意しない）。
この決定は段を設計に加えることへの同意であり、コマンドの送信の許可ではない。送信は端末の用意ができた後、
実行のたびにユーザーの許可を取る。対象端末は、端末名ではなくシリアルと IMEI の両方で照合する
（ユーザーの決定 2026-12-14。理由は Open Questions 11）。

仕様の出所は [api-doc の表記](../../apple-business-api-reference.md)に従い、✅ 実機確認済み /
📄 DocC 確認済み / ❓ 推測 で区別する。本書の要件は 📄 の範囲で書き、❓ の点は Open Questions に置く。

## Requirements

### Requirement 1: コマンドの実行

**Objective:** As a SDK 利用者, I want 端末のシリアル番号を指定してデバイス管理コマンドを実行できること, so that 端末のロック・紛失モード・消去などを SDK から行える

#### Acceptance Criteria

1. When 利用者がコマンド種別・対象シリアル・パラメータを指定して実行したとき, the Devices Service shall `POST /v1/mdmCommandExecutions` に、`data.type` を `mdmCommandExecutions` とし、`data.attributes` に `commandType` / `channel` / `targets`（シリアルごとに `{"serialNumber": "<シリアル>"}`）/ `commandParam` を入れた本文を送る
2. Where 利用者がチャネルを指定しなかった場合, the Devices Service shall `channel` に `DEVICE` を送る
3. Where 利用者がチャネルを指定した場合, the Devices Service shall 指定された値をそのまま `channel` に送る
4. Where 利用者がパラメータを指定しなかった場合, the Devices Service shall 本文に `commandParam` のキーを含めない
5. Where 利用者が真偽値のパラメータ（`preserveDataPlan` / `disallowProximitySetup`）に false を明示した場合, the Devices Service shall そのキーを false として送る
6. When API が 201 を返したとき, the Devices Service shall 実行 ID・`commandType`・`channel`・`devicesAccepted`・`devicesRejected` を返す
7. If API がエラー応答（400 / 401 / 403 / 409 / 422 / 429 など）を返したとき, the Devices Service shall ステータスコードと JSON:API エラーの `code` を判別できるエラーを返す
8. The Devices Service shall DocC の `MdmCommandType` の 9 値を、名前付きの定数として提供する
9. When 利用者が定数に無いコマンド種別の文字列を指定したとき, the Devices Service shall その文字列をそのまま `commandType` に送る

### Requirement 2: 送信前の入力検証

**Objective:** As a SDK 利用者, I want DocC に書かれた制約の違反を送信前に検出できること, so that 誤った指定のコマンドが API に届かない

#### Acceptance Criteria

1. If コマンド種別が空のとき, the Devices Service shall リクエストを送らずに入力エラーを返す
2. If 対象シリアルが 0 件のとき, the Devices Service shall リクエストを送らずに入力エラーを返す
3. If 対象シリアルが 100 件を超えるとき, the Devices Service shall リクエストを送らずに入力エラーを返す
4. If 対象シリアルに空文字列が含まれるとき, the Devices Service shall リクエストを送らずに入力エラーを返す
5. If コマンド種別が `ENABLE_LOST_MODE` で、`message` と `phoneNumber` がどちらも空のとき, the Devices Service shall リクエストを送らずに入力エラーを返す
6. When 対象シリアルがちょうど 100 件のとき, the Devices Service shall リクエストを送る
7. The 入力エラー shall `errors.Is` で入力エラーであると判別できる
8. The 入力エラーのメッセージ shall パラメータの値（パスワードを含む）を含まない

### Requirement 3: 実行状態の取得

**Objective:** As a SDK 利用者, I want 実行 ID から端末ごとの状態と集計を取得できること, so that コマンドが各端末で成功したか失敗したかを判断できる

#### Acceptance Criteria

1. When 利用者が実行 ID を指定して取得したとき, the Devices Service shall `GET /v1/mdmCommandExecutions/{id}` を、ID をパスエスケープして送る
2. When API が 200 を返したとき, the Devices Service shall `statusSummary`（`total` / `pending` / `acknowledged` / `error`）を返す
3. When API が 200 を返したとき, the Devices Service shall `perDeviceStatus` の各要素（`serialNumber` / `status` / `respondedAtDateTime` / `errorChain` の `localizedDescription` / `errorCode` / `errorDomain`）を返す
4. When API が 200 を返したとき, the Devices Service shall `commandType` / `channel` / `createdDateTime` / `error` / `devicesAccepted` / `devicesRejected` を返す
5. If 応答に `statusSummary` が無いとき, the Devices Service shall `statusSummary` が無いことを、全項目が 0 の集計と区別できる形で返す
6. If 実行 ID が存在しないとき, the Devices Service shall「見つからない」と判別できるエラーを返す
7. If 応答に DocC に無いキーが含まれるとき, the Devices Service shall エラーにせずにデコードする
8. The Devices Service shall DocC の例に現れる端末ごとの状態値（`Acknowledged` / `Error`）を、名前付きの定数として提供する

### Requirement 4: 全端末の応答までの待機

**Objective:** As a SDK 利用者, I want 全端末が応答するまで待つ補助があること, so that 自前でポーリングのループを書かずに済む

#### Acceptance Criteria

1. When 待機を開始したとき, the Devices Service shall 実行状態を直ちに 1 回取得し、以降は指定された間隔で取得を繰り返す
2. When 取得した `statusSummary.pending` が 0 のとき, the Devices Service shall その実行状態を返して待機を終える
3. While 取得した応答に `statusSummary` が無いか `pending` が 1 以上のあいだ, the Devices Service shall 取得を続ける
4. If 取得した実行全体の `error` が空でないとき, the Devices Service shall その実行状態を返して待機を終える
5. If ctx がキャンセルされたか期限を過ぎたとき, the Devices Service shall 最後に取得できた実行状態（1 回も取得できていなければ無し）と ctx のエラーを返す
6. If ctx 以外の原因で取得がエラーになったとき, the Devices Service shall 待機をやめて、最後に取得できた実行状態（無ければ無し）とそのエラーを返す
7. Where 間隔に 0 以下が指定された場合, the Devices Service shall 既定の間隔（10 秒）を使う

### Requirement 5: 破壊的なコマンドの安全策

**Objective:** As a SDK 利用者, I want 取り消せないコマンドを誤って送らないための手当てがあること, so that 実端末の消去・ロックなどの事故を防げる

#### Acceptance Criteria

1. If 実行の POST が 5xx を受けたとき, the Devices Service shall 再送せずに 1 回でエラーを返す
2. If 実行の POST が 429 を受けたとき, the Devices Service shall 待ってから再送する
3. The 実行メソッドの doc コメント shall 実端末に作用すること、取り消せないコマンドがあること、応答を受け取れなかったときは再実行の前に端末の状態を確かめることを記載する
4. The 各コマンド種別の定数の doc コメント shall DocC に書かれた対象・前提と、端末への影響を記載する
5. The 消去（`ERASE_DEVICE`）の定数の doc コメント shall 全コンテンツと設定が消え、取り消せないことを記載する
6. The パスワード系パラメータ（`newPassword` / `currentPassword` / `password`）の doc コメント shall 値が API の応答で返らず、保管は利用者の責務であることを記載する
7. The `examples/` 配下の実行可能なプログラム shall コマンドを送らない
8. The godoc の Example shall `go test` で実行されない（出力の検証を持たない）

### Requirement 6: 実機での確認（livetest）

**Objective:** As a メンテナ, I want ユーザーが許可した範囲（2026-12-09 確認: 可逆なコマンドまで）だけを実テナントで確認できること, so that 応答の形と待機の終了条件を、端末を壊さずに確かめられる

本要件は 1〜3 段目（可逆なコマンド）を扱う。4 段目（破壊的なコマンド）は Requirement 8。

#### Acceptance Criteria

1. When livetest を認証情報つきで実行したとき, the livetest Suite shall 存在しない実行 ID の取得が「見つからない」エラーになることを確認する
2. Where コマンド送信を許可する環境変数が設定されていない場合, the livetest Suite shall コマンドを 1 件も送らない
3. Where コマンド送信を許可する環境変数が設定されている場合, the livetest Suite shall 組織に無いシリアル宛てに `PLAY_LOST_MODE_SOUND` を実行し、応答（201 かエラーか、`devicesAccepted` / `devicesRejected`、続けて取得した `statusSummary` / `perDeviceStatus`）を記録する
4. Where コマンド送信を許可する環境変数と紛失モード用のシリアルが両方設定されている場合, the livetest Suite shall その端末で紛失モードの有効化・音の再生・解除を、各段階で全端末の応答を待ってから順に行う
5. If 紛失モード用の端末が監視下でないか、既に紛失モードのとき, the livetest Suite shall コマンドを送らずにスキップする
6. If 紛失モードの有効化を送った後、解除を確認できないままテストが終わるとき（有効化が受け付けられたか不明な場合を含み、6.9 の場合を除く）, the livetest Suite shall 後始末で紛失モードの解除を送る
7. The livetest Suite shall `PLAY_LOST_MODE_SOUND` / `ENABLE_LOST_MODE` / `DISABLE_LOST_MODE` 以外のコマンド種別を、Requirement 8 の条件を満たす場合を除いて送らない
8. Where 復旧用の環境変数に端末のシリアルが設定されている場合, the livetest Suite shall その端末へ紛失モードの解除だけを送る
9. If 紛失モードの有効化が受け付けられなかったと確定したとき（4xx のエラー応答、または受付 0 件・拒否 1 件の応答）, the livetest Suite shall 後始末で解除を送らない
10. If 後始末で送った解除を確認できないとき, the livetest Suite shall その結果と、復旧用の環境変数を使った解除の手順を出力する

### Requirement 7: ドキュメント

**Objective:** As a SDK 利用者, I want 新しい API と、その仕様の確からしさが文書で分かること, so that 推測の仕様を事実と取り違えない

#### Acceptance Criteria

1. The API リファレンスとデータ型の文書 shall 2 つのエンドポイントと関連型を、出所マーク（✅ / 📄 / ❓）付きで記載する
2. The CHANGELOG / README / ROADMAP shall 追加した API を記載する
3. When livetest で挙動を確認できたとき, the 文書 shall その挙動の出所マークを ✅（demo、日付）にする
4. The livetest の README shall コマンドを送るテストの有効化方法、送るコマンド、紛失モードが残ったときの復旧手順を記載する

### Requirement 8: 破壊的なコマンドの実機確認（使い捨ての iPhone 1 台）

**Objective:** As a メンテナ, I want 使い捨ての iPhone 1 台に限って `CLEAR_PASSCODE` と `ERASE_DEVICE` を実テナントで確認できること, so that 取り消せないコマンドの応答の形と端末の挙動を、テナントの他の端末を巻き込まずに確かめられる

#### Acceptance Criteria

1. Where コマンド送信を許可する環境変数（Req 6）、破壊的なコマンドの種別を指定する環境変数、対象シリアルを指定する環境変数、対象 IMEI を指定する環境変数の 4 つが設定されている場合, the livetest Suite shall 指定された 1 種類のコマンドだけを、その端末 1 台に送る
2. Where 破壊的なコマンドの種別を指定する環境変数が設定されていない場合, the livetest Suite shall `CLEAR_PASSCODE` と `ERASE_DEVICE` を送らない
3. If 破壊的なコマンドの種別を指定する環境変数の値が `CLEAR_PASSCODE` でも `ERASE_DEVICE` でもないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
4. If 対象シリアルが空、複数（カンマ区切り）、または空白を含むとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
5. If 対象 IMEI が、対象端末の詳細にある IMEI のどれとも一致しないとき（どちらも空白を除いて比べる）, the livetest Suite shall コマンドを送らずにテストを失敗させる
6. If 対象端末が監視下でないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
7. If 対象端末が紛失モードのとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
8. If 対象端末が iPhone でないとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
9. If 対象端末が個人の Apple アカウントによるアクティベーションロック中のとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
10. If 対象端末の情報（シリアルで絞り込んだ端末の一覧、端末の詳細、アクティベーションロックの状態）を取得できないか、一覧が 1 件でないか、取得した端末のシリアルが指定と一致しないか、端末の詳細に IMEI が無いか、空白を除くと数字 15 桁でない IMEI が端末の詳細にあるとき, the livetest Suite shall コマンドを送らずにテストを失敗させる
11. The livetest Suite shall 8.5〜8.10 の確認を、送信の直前にその時点の端末情報で行う
12. When `ERASE_DEVICE` を送るとき, the livetest Suite shall `preserveDataPlan` と `disallowProximitySetup` を true と明示して送る
13. When 破壊的なコマンドを送ったとき（8.18 の場合を除く）, the livetest Suite shall 実行の応答（受付数・拒否数、またはエラーのステータスとコード）、待機中に取得した `statusSummary` の推移、端末ごとの `status` と `errorChain` を記録し、成否を判定しない
14. When 破壊的なコマンドの待機を終えたとき, the livetest Suite shall 送信前と送信後の端末の詳細（端末名・最終登録日時・最終チェックイン日時・消去状態・紛失モードの状態）を記録し、成否を判定しない
15. Where 対象シリアルが設定され、破壊的なコマンドの種別が設定されていない場合（対象 IMEI の設定の有無によらない）, the livetest Suite shall コマンドを送らずに、その端末の詳細とアクティベーションロックの状態を記録する（消去後の再登録の確認に使う）
16. The livetest の README shall 4 段目の対象端末の準備手順（パスコードを設定する、個人の Apple アカウントでサインインしない）、対象 IMEI を API の出力からではなく端末の画面から書き写す手順、有効化方法、`CLEAR_PASSCODE` → `ERASE_DEVICE` の順に 1 種類ずつ実行する手順、消去後の確認手順を記載する
17. The livetest Suite shall Mac 向けのコマンド（`DEVICE_LOCK` / `SET_RECOVERY_LOCK` / `ROTATE_FILE_VAULT_KEY` / `SET_FIRMWARE_PASSWORD`）を送らない
18. If 破壊的なコマンドが受け付けられたか不明なとき（5xx のエラー応答、応答を受け取れない、応答を解析できない）, the livetest Suite shall 再送せずにテストを失敗させる
19. If 対象 IMEI が、空白を除くと数字 15 桁でないとき（空を含む）, the livetest Suite shall コマンドを送らずにテストを失敗させる
20. The livetest Suite shall IMEI の値を、ログ・失敗の文面・端末の記録に出力しない（出力するのは、一致したかどうか、形式が正しいかどうか、件数だけ）
21. Where 対象シリアルと対象 IMEI が設定され、破壊的なコマンドの種別が設定されていない場合, the livetest Suite shall 対象 IMEI が端末の詳細にある IMEI のどれかと一致するかを記録する

## Non-Functional Requirements

### NFR 1: 互換性・依存

1. The 変更 shall 既存の公開 API のシグネチャと挙動を変えない
2. The 変更 shall 新規の外部依存を追加しない
3. The 公開シンボルの doc コメント shall 英語で書く

### NFR 2: 並行開発との衝突回避

1. The 変更 shall #66 が変更する `devices/types.go` / `devices/filter.go` / `livetest/live_test.go` を変更しない

## Out of Scope

- コマンドごとの専用メソッド（`EraseDevices` / `EnableLostMode` など）
- シリアル番号以外での対象の指定、実行の一覧取得（どちらも API に無い）
- `fields[mdmCommandExecutions]` による応答属性の絞り込み
- `examples/write-test` へのコマンド実行の追加
- Mac 向けのコマンド（`DEVICE_LOCK` / `SET_RECOVERY_LOCK` / `ROTATE_FILE_VAULT_KEY` / `SET_FIRMWARE_PASSWORD`）の実機確認（Mac を用意しないため。`DEVICE_LOCK` は DocC 上 Mac / Apple Vision Pro 向け）
- `ERASE_DEVICE` / `CLEAR_PASSCODE` の実機確認のうち、Requirement 8 の使い捨ての iPhone 1 台以外の端末を対象にするもの
- 消去後の設定アシスタントの操作と再登録の自動待機（人が操作し、確認は 8.15 の読み取りで別途行う）
- `keyType` の値の定数化と、コマンド種別とパラメータの組み合わせの検証（DocC に値の一覧が無いため）

## Open Questions

DocC で確定しなかった点。設計の仮案は [design.md](./design.md) の「DocC で確定しなかった点の扱い」。

1. `channel` の取りうる値（DocC は値の一覧を持たず、例に `DEVICE` があるだけ）
2. 実行全体の `error`（DocC に説明が無い）の意味。待機を終える条件に含めてよいか
3. 拒否された端末（`devicesRejected`）とオフラインの端末が、`statusSummary.total` / `pending` に数えられるか
4. `perDeviceStatus[].status` の値の一覧（例は `Acknowledged` / `Error` のみ）。応答前の端末が `perDeviceStatus` に現れるか
5. `ROTATE_FILE_VAULT_KEY` の `keyType` の値、`SET_FIRMWARE_PASSWORD` での `password` と `newPassword` の使い分け
6. `DEVICE_LOCK`（Mac）の解除用 PIN の扱い（`MdmCommandParams` に PIN が無い）
7. 全対象が拒否されたときの応答（201 で `devicesAccepted` = 0 か、エラー応答か）
8. 組み込みのデバイス管理サービスが、`CLEAR_PASSCODE` に必要なアンロックトークンを預かっているか（DocC は「エスクロー済みのアンロックトークンが必要」と書くが、API に確かめる項目が無い）
9. `ERASE_DEVICE` の `preserveDataPlan` / `disallowProximitySetup` を省略したときの既定値（DocC に記述が無い）
10. 消去後に端末が `mdmDevices` に残るか・設定アシスタントの後に戻るか、`lastEnrollment` / `deviceEraseStatus` / `deviceName` が変わるか
11. 端末で変更した端末名が、API の `deviceName` に反映されるか、反映されるならいつか（✅ demo 2026-12-12: 変更後のチェックインから約 18 分の時点では、詳細にも一覧にも出ていなかった。もっと遅れて反映される可能性は ❓。このため端末名は対象端末の照合に使わず、記録だけにする）
12. 組織の端末管理サービスによるアクティベーションロック（種別 `MDM`）が掛かった端末を消去したとき、設定アシスタントで止まらずに進めるか
13. 紛失モードでない端末（有効化が届いていない端末を含む）へ `DISABLE_LOST_MODE` を送ったときの応答と、端末の挙動

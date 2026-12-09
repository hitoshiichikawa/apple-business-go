# Tasks

Issue: [#68](https://github.com/hitoshiichikawa/apple-business-go/issues/68) / Design: [design.md](./design.md)

前提: Task 6 と Task 7 は #66（mdmDevices の読み取り）のマージ後に行う。Task 1〜5 は #66 と衝突しない
ファイル（`devices/mdmcommands*.go`）だけを触る。`devices/types.go` / `devices/filter.go` /
`livetest/live_test.go` は変更しない（NFR 2.1）。

- [ ] 1. 定数・型・入力検証を追加する
  - `devices/mdmcommands.go` に `MdmCommand*`（9 値）、`MdmCommandChannelDevice`、`MdmCommandDeviceStatus*`（2 値）、`MaxMdmCommandTargets`、`ErrInvalidMdmCommand`、`ExecuteMdmCommandInput`、`MdmCommandParams`、`MdmCommandExecution` / `MdmCommandExecutionAttributes` / `MdmCommandStatusSummary` / `MdmPerDeviceStatus` / `MdmErrorChainItem` を置く
  - `validateMdmCommandInput` を design の表どおりに実装する。エラー文言に値を入れない
  - 単体テスト: 定数の値が DocC と一致、検証の表駆動（境界 100 / 101 を含む）、`errors.Is`、パスワードの値がエラー文字列に出ない
  - _Requirements: 1.8, 2.1, 2.2, 2.3, 2.4, 2.5, 2.6, 2.7, 2.8, 3.8, NFR 2.1_
- [ ] 2. コマンドの実行 `ExecuteMdmCommand` を追加する
  - 本文の組み立て（`channel` の既定値、`commandParam` の省略、`*bool`）と `applebusiness.Create`
  - 単体テスト: DocC の要求例との JSON 一致、201 の DocC 例のデコード、422 の `APIError`、未知の種別をそのまま送る、検証違反でサーバの受信 0 回、500 で 1 回、429 の後 201 で 2 回
  - _Requirements: 1.1, 1.2, 1.3, 1.4, 1.5, 1.6, 1.7, 1.9, 2.1, 2.2, 2.3, 2.4, 2.5, 2.6, 5.1, 5.2_
- [ ] 3. 実行状態の取得 `GetMdmCommandExecution` を追加する
  - 単体テスト: ID のパスエスケープ、200 の DocC 例（`errorChain` を含む）のデコード、`statusSummary` 無しで nil、404 で `IsNotFound`、未知のキーを含む応答
  - _Requirements: 3.1, 3.2, 3.3, 3.4, 3.5, 3.6, 3.7_
- [ ] 4. 待機 `PollMdmCommandExecution` を追加する
  - `mdmCommandExecutionDone`（`error` が空でない、または `statusSummary` があり `pending == 0`）と、`mdmCommandPollDefaultInterval`（10 秒、テストで差し替える var）
  - 取得エラー時と ctx 切れのときは、最後に取得できた状態をエラーと一緒に返す
  - 単体テスト: design の Testing Strategy の「待機」の 5 ケース
  - _Requirements: 4.1, 4.2, 4.3, 4.4, 4.5, 4.6, 4.7_
- [ ] 5. 安全策の doc コメントと godoc Example を整える
  - `ExecuteMdmCommand`: 実端末に作用すること、取り消せない種別があること、5xx・ネットワークエラーでは再送しないこと、応答が不明なときは `MdmDeviceDetails` で端末の状態を確かめること、アプリ層での権限制御と監査の推奨
  - 各 `MdmCommand*` 定数: DocC の対象・前提と影響（`ERASE_DEVICE` は Irreversible、`ENABLE_LOST_MODE` は 12078 の注記）
  - `PollMdmCommandExecution`: ctx に期限を付けること、期限切れでも最後の状態が返ること、`DevicesAccepted == 0` なら待っても進まないこと
  - パスワード系フィールド: 応答で返らず保管は呼び出し側の責務、入力を `%+v` でログに出さない
  - `devices/mdmcommands_example_test.go` に `ExampleService_ExecuteMdmCommand`（`ENABLE_LOST_MODE` → 待機 → `PerDeviceStatus` の確認、`// Output:` なし）
  - `examples/` は変更しない
  - _Requirements: 5.3, 5.4, 5.5, 5.6, 5.7, 5.8, NFR 1.3_
- [ ] 6. livetest を追加する (P)
  - #66 のマージ後に行う（`MdmDeviceDetailAttributes.IsSupervised` を使う）
  - `livetest/mdmcommands_live_test.go`: `TestMdmCommandExecution_BogusID_IsNotFound` / `TestMdmCommand_UnknownSerial` / `TestMdmCommand_LostModeCycle` / `TestMdmCommand_RecoverLostMode`、許可リスト付きの `sendLiveCommand`
  - 環境変数 `AXM_LIVETEST_MDM_COMMANDS` / `AXM_LIVETEST_LOST_MODE_SERIAL` / `AXM_LIVETEST_LOST_MODE_RECOVER` で段階的に有効にする
  - `livetest/README.md` に有効化方法・送るコマンド・`-timeout 30m`・復旧手順を書く
  - `go vet -tags livetest ./livetest` が通る
  - _Requirements: 6.1, 6.2, 6.3, 6.4, 6.5, 6.6, 6.7, 6.8, 7.4_
  - _Boundary: MdmCommands Livetest_
  - _Depends: 4_
- [ ] 7. ドキュメントを更新する (P)
  - #66 のマージ後に行う
  - `docs/apple-business-api-reference.md` §3.7、`docs/apple-business-api-datatypes.md` の MdmCommand 系の型、`README.md`、`CHANGELOG.md`、`ROADMAP.md`
  - DocC で確定したものは 📄、確定しなかった点（design の表の 1〜8）は ❓ で書く
  - _Requirements: 7.1, 7.2_
  - _Boundary: Docs_
  - _Depends: 5_
- [ ] 8. 実機で確認し、結果を文書に反映する
  - **実行前に、ユーザーへ最終確認を取る**（送る段階、紛失モードを試す端末のシリアル、実行する時間帯）。許可の範囲は「可逆なコマンドまで」（2026-12-09）。破壊的なコマンドは送らない
  - 確認できた挙動を docs の ✅（demo、日付）にする。観測値（確定しなかった点 1〜4・7 の答え）は `impl-notes.md` に記録する
  - 観測が design の仮案と食い違ったら、spec を書き換えずに PR 本文の「確認事項」に挙げる
  - _Requirements: 7.3_
  - _Depends: 6, 7_
- [ ] 9. 全体の検証
  - `go build ./...` / `go vet ./...` / `go test -race ./...` / `golangci-lint run` / `gofmt -l` が差分なし
  - `git diff --stat origin/main` に `devices/types.go` / `devices/filter.go` / `livetest/live_test.go` が無い。`go.mod` に新規依存が無い
  - _Requirements: NFR 1.1, NFR 1.2, NFR 2.1_

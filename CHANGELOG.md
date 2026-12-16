# Changelog

形式は [Keep a Changelog](https://keepachangelog.com/) に準拠し、バージョニングは SemVer（1.0 までは破壊的変更があり得る）。

## [Unreleased]

## [0.16.0] - 2026-12-16

### Added
- **デバイス管理コマンド（Apple Business API 2.9、2026-12-08 追加）**（#68）: `devices.ExecuteMdmCommand(ctx, in)`（`POST /v1/mdmCommandExecutions`）、`GetMdmCommandExecution(ctx, id)`（`GET /v1/mdmCommandExecutions/{id}`）、`PollMdmCommandExecution(ctx, id, interval)` を追加。入力は `ExecuteMdmCommandInput`（`CommandType` / `Channel`〈既定 `DEVICE`〉/ `SerialNumbers` / `Params *MdmCommandParams`）、応答は `MdmCommandExecution`（`StatusSummary` / `PerDeviceStatus` / `ErrorChain`）。定数 `MdmCommand*`（9 種）、`MdmCommandChannelDevice`、`MdmCommandDeviceStatusAcknowledged`（`ACKNOWLEDGED`）/ `MdmCommandDeviceStatusPending`（`PENDING`）/ `MdmCommandDeviceStatusError`（`ERROR`）、`MaxMdmCommandTargets`（100）。送信前に DocC の制約（シリアル 1〜100 件・空のシリアル・種別が空・`ENABLE_LOST_MODE` の `message` か `phoneNumber`）を確かめ、違反は送らずに `ErrInvalidMdmCommand` を返す（文言にパラメータの値を入れない）。実行の POST は 429 でだけ再送し、5xx・ネットワークエラーでは再送しない（コアの既存方針）。待機は `statusSummary.pending == 0` か実行全体の `error` が空でないまで（既定の間隔 10 秒。ctx の期限切れでも最後の状態を返す）。各定数と `ExecuteMdmCommand` の doc コメントに、端末への影響（`ERASE_DEVICE` は取り消せない）と、応答が不明なときは送り直す前に端末の状態を確かめることを書いた。📄 公式 DocC の定義と例どおり（単体テストは DocC の要求・応答の例を使う）。ただし端末ごとの `status` は、DocC の例（`Acknowledged` / `Error`）ではなく実際の応答に合わせた（✅ demo 2026-12-15 で `ACKNOWLEDGED`。`ERROR` は未観測で、同じ表記と仮定。#72）。✅ 実機（demo, 2026-12-15）で iPhone 向けの 5 種（紛失モードの 3 種・`CLEAR_PASSCODE`・`ERASE_DEVICE`）の実行・取得・待機と、全対象が拒否されたときの応答（成功の応答で `DevicesAccepted` = 0、実行 ID は空）を確認。**`ERASE_DEVICE` の実行は、端末が消去されて再登録した後も `PENDING` のままで、`PollMdmCommandExecution` は ctx の期限まで終わらない**（#74。doc コメントと README に記載）。❓ `ERROR` などほかの `status` の値・受け付けと拒否が混ざったときの数え方などは、docs に ❓ として記載。Mac 向けの 4 種は実機での確認が未実施。`examples/` からはコマンドを送らない。
- `livetest` にデバイス管理コマンドの確認を追加（#68）。どの段も環境変数で明示的に有効にしたときだけコマンドを送る: 存在しない実行 ID の 404（送信なし）、組織に無いシリアル宛ての `PLAY_LOST_MODE_SOUND`（`AXM_LIVETEST_MDM_COMMANDS=1`）、紛失モードの有効化 → 音 → 解除（`AXM_LIVETEST_LOST_MODE_SERIAL`。解除の後始末は有効化の送信前に登録）、使い捨ての iPhone 1 台への `CLEAR_PASSCODE` / `ERASE_DEVICE`（`AXM_LIVETEST_DESTRUCTIVE` / `_SERIAL` / `_IMEI`。送信直前にシリアルと IMEI の一致・監視下・紛失モードでない・iPhone・個人のアクティベーションロックでないことを確かめる）。手順は `livetest/README.md`。
- `livetest` の 4 段目の `ERASE_DEVICE` で、送信から再登録までの実行と端末の状態の推移を 30 秒ごとに記録する（#76）。再登録の判定には送信前に読んだ `lastEnrollment` を使う。送信せずに推移を記録する `AXM_LIVETEST_DESTRUCTIVE_WATCH`（例 `30m`）を追加。✅ demo 2026-12-15: 消去の後、詳細は受け付けから 1 秒以内に 404 になり、再登録（承認待ちになったときは承認）の後に戻った。`deviceEraseStatus` は前後とも `NOT_ERASED`、実行は 40 分 `PENDING` のまま。
- **Apple MDM 登録デバイスの絞り込み（Apple Business API 2.9、2026-12-08 追加）**: `devices.ListMdmDevicesFiltered(ctx, f, q)` と `devices.MdmDeviceFilter` を追加。`GET /v1/mdmDevices` の `filter[...]`（シリアル・名前・製品ファミリ・マーケティング名・モデル識別子・プラットフォーム・容量・登録種別・UDID・ビルド・OS バージョンとその範囲・リリース版か・監視／Apple シリコン／マルチユーザ／SIP／ファイアウォール／FileVault・最終チェックイン／最終登録の日時範囲・空き／総容量（バイト）の範囲・インストール済みアプリの bundle ID／名前／バージョン範囲）をすべて扱う。`MdmDeviceFilter.Query(base)` は新しい `url.Values` を返し（`base` は変更しない）、`ListMdmDevices` や `applebusiness.ListSeq` にも渡せる。値の型として `BoolFilter`（`FilterTrue` / `FilterFalse`）、`VersionFilter`、`CapacityFilter` を追加し、日時は既存の `TimeFilter` を使う。`IncludeInstalledAppCount` で `installedAppCount` も返す（`fields[mdmDevices]` に追加。base に無ければ DocC の全属性を並べる）。📄 クエリ名・値は公式 DocC（`get-apple-mdm-enrolled-devices`）どおり。✅ 実テナント（2026-12-09、`livetest`）で `filter[serialNumber]` / `filter[productFamily]` / `filter[platform]` / `filter[enrollmentType]` / `filter[deviceCapacity]` / `filter[lastCheckIn][GTE]` が効くことを確認。⚠️ ✅ 同じテナントで、`filter[isSupervised]` / `filter[osVersion]` / `filter[lastCheckIn]` / `filter[deviceCapacityInBytes]` など端末が報告する値の絞り込みは、最近チェックインした端末（9 台中 3 台）にしか一致しなかった。`filter[model]` はモデル識別子（カンマを含む）で 0 台だった（❓ 原因はいずれも不明。godoc と docs に記載）。
- `devices.MdmDeviceDetailsWithInstalledApps(ctx, id)`（API 2.9）: 端末のインストール済みアプリ（最大 100 件）も返す詳細取得。`installedApps` は `fields[mdmDeviceDetails]` で指定したときだけ返り、`fields` を指定すると指定した属性だけが返るため、DocC の全 30 属性を並べて送る。✅ 実テナントで、全属性を並べた応答が既定の応答と同じ属性を返すことを確認（demo にアプリの入った端末が無く、`installedApps` の要素は 📄 のみ）。
- mdmDevices の新属性（API 2.9）: `MdmDeviceAttributes` に `Model` / `DeviceCapacity` / `InstalledAppCount`、`MdmDeviceDetailAttributes` に `UDID` / `BuildVersion` / `IsSupervised` / `IsAppleSilicon` / `IsMultiUser` / `IsSystemIntegrityProtectionEnabled` / `IsUserApprovedMdm` / `IsDeclarativeManagementEnabled` / `LastEnrollment` / `DeviceCapacityInBytes` / `AvailableDeviceCapacityInBytes` / `InstalledApps`、型 `InstalledApp`。定数 `MdmDeviceProductFamily*`（`PRODUCT_FAMILY_*`。✅ 一覧の `productFamily` もこの表記）、`Platform*`（`filter[platform]` 用。✅ 詳細の `platform` はモデル識別子で、この値ではない）、`EnrollmentType*`。
- `livetest` に mdmDevices の絞り込み・詳細の実機確認（読み取りのみ）を追加。端末が報告する値の絞り込みとモデル識別子での絞り込みは、結果を記録するだけで成否は判定しない。`examples/dump-all` に `/v1/mdmDevices` と `/details` を追加。

### Deprecated
- `MdmDeviceDetailAttributes.StorageFreeCapacity` / `StorageTotalCapacity`（GB）: Apple が API 2.9 で非推奨にしたため。`AvailableDeviceCapacityInBytes` / `DeviceCapacityInBytes` を使うこと（フィールドは引き続きデコードされる）。

### Changed
- `docs/apple-business-api-datatypes.md` / `docs/apple-business-api-reference.md` を API 2.9 の公式 DocC と実機結果で更新。reference.md に、これまで載っていなかった `/v1/mdmDevices` と `/v1/mdmDevices/{id}/details` の行を追加した。
- docs と `livetest/README.md` に、3 回目の `ERASE_DEVICE` の記録と、消去の後の「承認待ち」の観測を追記（#80）。✅ demo 2026-12-15: 承認待ちになったのは 3 回中 1 回目だけ。demo テナントには AppleCare+ for Business のプランが無く、Apple Business のユーザガイドの「デバイスサブスクリプションのあるデバイスは手動の承認が要る」では説明できない（❓ 条件は不明）。

## [0.15.0] - 2026-11-06

### Added
- **Webhook 管理 API（Apple Business API 2.8、2026-11-04 追加）**（#59）: `webhooks` パッケージを新設。`List` / `Get` / `Create` / `Update` / `Delete`（`/v1/webhooks`）、`Deliveries`（`/v1/webhooks/{id}/deliveries`。作成日時の範囲 `from` / `to` は必須の引数（DocC では任意だが、実機は両方が無いと 400、未来の日時は 409。✅ 2026-11-06）。`to` がゼロなら現在時刻。`DeliveryFilter` で状態を指定でき、`IncludeEvents` で送ったイベントも取得。`included` はパッケージ内の応答型で受け、`DeliveryList.Event` で引ける）、`Redeliver`（`POST /v1/webhookDeliveries`）、`Ping`（`POST /v1/webhookPings`）。型 `Webhook` / `Delivery` / `Event`、定数 `EventType*`（購読できる 4 種）/ `DeliveryState*`。`secret` は書き込み専用で応答に含まれない。📄 公式 DocC の定義どおり。✅ 実テナント（2026-11-06、`livetest`）で作成〜削除・ping・配信一覧・再配信を確認（名前解決できない URL への ping は `FAILED` と `errorMessage` で記録される）。
- `auditevents` に API 2.8 の監査イベントを追加（#59）: `TypeWebhookCreated` / `TypeWebhookUpdated` / `TypeWebhookDeleted`（計 53 種）、`CategoryWebhookActivity`、`SubjectWebhook`、ペイロード型 `Webhook`（WEBHOOK_CREATED / WEBHOOK_UPDATED 共用）。✅ 実機（2026-11-06）で 3 種とも記録されることを確認。`enabled` は DocC どおり文字列（`"true"`）で、`WEBHOOK_UPDATED` には変更した属性だけが入る。
- `examples/dump-all` に Webhooks 節（読み取りのみ）、`livetest` に `TestWebhook_Lifecycle`（作成〜削除。書き込みあり）を追加（#59）。
- **Webhook 通知の受信補助**（#60）: HTTP サーバは持たずに、受け取った本文とヘッダだけで使える関数を `webhooks` に追加。`VerifySignature(secret, body, signature)`（`x-apple-signature: hmacsha256=<hex>` を定数時間で比較。失敗は `ErrInvalidSignature`）、`VerifyRequest(r, secret, maxBytes)`（本文を上限付き〈既定 1 MiB〉で読み、検証し、`r.Body` を戻す。超過は `ErrBodyTooLarge`）、`ParseNotification(body)`（`{data:{type,id,version,attributes,relationships}}`。`DecodeAttributes` / `Instance` / `EventType` / `IsPing`）。通知の種類の定数 `Notification*`（camelCase。購読用の `EventType*` とは表記が異なるため `EventType()` で対応づける）と、属性型 `DeviceChanged` / `AssignedServerChanged` / `WarrantyChanged` / `PingCreated`。📄 公式記事の HMAC テストベクタと各イベントの例で単体テスト。署名の対象は本文だけでタイムスタンプが無いため、再送の重複除去は `Notification.ID` で利用者が行う。✅ 実テナント（2026-11-06）で、配信一覧の ping イベントの `payload` を `ParseNotification` で解析できることを確認。ただし公式記事の例と違い、その payload には `id` が無かった（デバイスのイベントの `id` は実機未確認）。Apple からの実際の POST での署名検証は、受け口が無いため未確認（📄 テストベクタのみ）。

### Fixed
- **`auditevents.ListRange` が `end` のゼロ値で 400 になる不具合を修正**（#63）: 実際の API は `filter[endTimestamp]` も必須（✅ 2026-11-06。省くと 400 `PARAMETER_ERROR.REQUIRED`）だが、`ListRange` は `end` がゼロ値のときこれを送っていなかった。ゼロ値なら現在時刻を送るように変更（API は未来の日時も受け付けるため、時計のずれの影響はない）。**挙動の変更**: これまでエラーになっていた呼び出しが、開始時刻から現在までの監査イベントを返すようになる。`List` / `ListRange` の doc コメントと docs の「`filter[endTimestamp]` は任意」という記述も訂正。

## [0.14.1] - 2026-11-06

### Fixed
- Activation Lock ステータス取得の API バージョン表記を、公式の API changelog（developer.apple.com）に合わせて「Apple Business API 2.6、2026-09-16」から「API 2.5（Apple School Manager API 1.7）、2026-09-15」に訂正。`devices.ActivationLockStatus` などの doc コメント、README、docs、ROADMAP、examples、livetest、CHANGELOG の [0.13.0] 項が対象。監査イベントの拡充（API 2.6）の日付も同 changelog に合わせて 2026-09-23 → 2026-09-24 に訂正。以前の日付は Apple Business リリースノート（利用者向け）の掲載日で、`docs/apple-business-api-datatypes.md` では両方を併記した。これにより、同ファイルで ❓未確認としていた「2.5 / 2.6 のどちらで入ったか」も解消。コードの動作は変わらない（v0.13.0 のタグメッセージの「API 2.6」は変更しない）。

## [0.14.0] - 2026-11-06

### Added
- **orgDevices の絞り込み（Apple Business API 2.7 / Apple School Manager API 1.8、2026-10-29 追加）**（#55）: `devices.ListFiltered(ctx, f, q)` と `devices.DeviceFilter`（`SerialNumbers` / `OrderNumbers` / `ProductFamilies` / `PurchaseSourceTypes` / `Statuses` / `AddedToOrgDateTime` / `OrderDateTime`）を追加。`DeviceFilter.Query(base)` は `filter[...]` を設定した新しい `url.Values` を返し（`base` は変更しない）、`List` や `applebusiness.ListSeq` にもそのまま渡せる。複数値は公式どおりカンマ区切りの 1 パラメータで送る。日時は `TimeFilter`（`Equal` / `GT` / `GTE` / `LT` / `LTE`。UTC の RFC 3339、秒精度）で、`filter[addedToOrgDateTime][GTE]` などの範囲指定にも対応。📄 クエリ名・値は公式 DocC（`get-org-devices`）の定義どおり。割り当て状態のキーは `filter[status]`。✅ 実テナント（2026-11-06、`livetest`）で、`filter[status]`（13 台が ASSIGNED 11 台 / UNASSIGNED 2 台に分かれる）・`filter[serialNumber]`（1 値、カンマ区切りの 2 値）・`filter[productFamily]`（端末の無い `Mac` で 0 台＝無視されていない）・`filter[addedToOrgDateTime][GTE]`（10 年後で 0 台）が効くことを確認。`filter[orderNumber]` / `filter[purchaseSourceType]` / `filter[orderDateTime]`、`[GT]` / `[LT]` / `[LTE]`、演算子なしの日時指定は未確認（📄 のみ）。
- `devices` に列挙値の定数を追加（#55）: `ProductFamily*`（`Mac` / `iPhone` / `iPad` / `iPod` / `AppleTV` / `Watch` / `Vision`。`DeviceAttributes.ProductFamily` と同じ表記で、MDM サーバ用の大文字の `MdmProductFamily*` とは異なる）、`PurchaseSourceType*`（`APPLE` / `RESELLER` / `MANUALLY_ADDED`）、`DeviceStatus*`（`ASSIGNED` / `UNASSIGNED`）。
- `livetest` に orgDevices フィルタの実機確認を追加（#55）: `filter[status]` / `filter[serialNumber]`（1 値、カンマ区切りの 2 値）/ `filter[productFamily]`（1 台目と同じファミリ、別のファミリ）/ `filter[addedToOrgDateTime][GTE]`（1 台目の追加日時、10 年後）を渡して 200 になり、返った端末（1 ページ目）が条件を満たすことを確かめる。別ファミリと 10 年後の確認は、Apple がフィルタを無視して全件を返していないことを見分けるためのもの。

## [0.13.0] - 2026-10-20

### Added
- **Activation Lock ステータス取得（Apple Business API 2.5 / Apple School Manager API 1.7、2026-09-15 追加。v0.13.0 のリリース時は「API 2.6、2026-09-16」と誤記）**（#49）: `devices.ActivationLockStatus`（`GET /v1/orgDevices/{id}/activationLockStatus`）。`ActivationLockStatus` / `ActivationLockStatusAttributes`（`isLocked` / `lockType`）と `ActivationLockType` の定数（`ActivationLockTypeMDM` / `ActivationLockTypeUser` / `ActivationLockTypeNone`）を追加。ID はシリアル番号で、組織が管理していないデバイスは 404（`applebusiness.IsNotFound`）。✅ demo テナント（2026-10-14、`livetest`）で管理下デバイスの読み取り（`isLocked=false` / `lockType=NONE`）と未管理シリアルの 404 を確認。公式注記: デバイスが管理対象として無効な internal-only のロック状態を報告した場合、予期しないサーバーエラーで失敗することがある。
- **監査イベントの拡充（Apple Business API 2.6、2026-09-24 追加）**（#49）: `AuditEventType` に追加された 17 種（`ROLE_CREATED` / `ROLE_UPDATED` / `TERMS_ACCEPTED` / `DOMAIN_FEDERATION_ENABLED` / `DOMAIN_FEDERATION_DISABLED` / `BATCH_PASSWORD_RESET_INITIATED` / `EXTERNAL_ACCOUNT_INVITED` / `ACCOUNT_IMAGE_SET` / `ACCOUNT_IMAGE_REPLACED` / `ACCOUNT_IMAGE_REMOVED` / `IDP_CREATED` / `IDP_UPDATED` / `IDP_DELETED` / `IDP_ACCOUNT_SYNC_ENABLED` / `IDP_ACCOUNT_SYNC_DISABLED` / `APPLE_SERVICES_SETTINGS_UPDATED` / `ACCOUNT_PASSWORD_CHANGED`）を `auditevents.Type*` 定数に追加（計 50 種）。フィールドを持つペイロード型 `RoleCreated` / `RoleUpdated` / `TermsAccepted` / `DomainFederationEnabled` / `DomainFederationDisabled` / `BatchPasswordResetInitiated` / `AccountPasswordChanged` / `IDPCreated` / `IDP`（IDP_UPDATED / IDP_DELETED 共用）/ `IDPAccountSync`（ENABLED / DISABLED 共用）/ `AppleServicesSettingsUpdated` を追加（`Payload(&v)` でデコード）。✅ `filter[type]=ROLE_UPDATED`（API 2.6 追加値）を渡した `GET /v1/auditEvents` が 200 を返すことを demo テナント（2026-10-14）で確認。
- `auditevents` に列挙値の定数を追加（#49）: 新規の `AuditEventIdpVendorName`（`IDPVendorGoogle` / `IDPVendorMicrosoft` / `IDPVendorMicrosoftOIDC` / `IDPVendorGenericIDP`）と `AuditEventIdpProtocol`（`IDPProtocolOIDC` / `IDPProtocolSAML`）、および `AuditEventCategory`（`Category*`。API 2.6 で `ACCESS_MANAGEMENT` 追加）/ `AuditEventSubjectType`（`Subject*`。API 2.6 で `ROLE` / `IDP` / `INVITATION` 追加）/ `AuditEventActorType`（`Actor*`）/ `AuditEventOutcome`（`Outcome*`）。
- `examples/dump-all` の Devices セクションに `/activationLockStatus` を追加。`livetest` に Activation Lock の読み取り（観測値を記録）・存在しないシリアルの 404、`filter[type]` に API 2.6 の新種別を渡す監査イベント読み取りを追加（#49）。

### Changed
- `docs/apple-business-api-datatypes.md` / `docs/apple-business-api-reference.md` を API 2.6 の公式 DocC で更新（#49）: `ActivationLockStatus` と `OrgDevice.Relationships.activationLockStatus`、監査イベント 50 種とペイロード、`GET /v1/auditEvents` のクエリ（`filter[actorId]` / `filter[subjectId]` / `filter[type]` / `fields[auditEvents]` / `limit` / `cursor`）を 📄 で確定。旧記載の snake_case のクエリ名（`start_timestamp` 等、❓二次情報）を訂正。`OrgDevice.Attributes` / `AuditEventCommonAttributes` / 既存ペイロード・既存列挙（`ConfigurationType` / `UserStatus` 等）に変更が無いことも確認。

## [0.12.0] - 2026-10-20

### Changed
- `docs/apple-business-api-reference.md` のレート制限を実測で更新。API 側 `429` には `Retry-After`（秒数形式、実測値 `60`）が付き、`X-RateLimit-*` 系のヘッダーは無いことを demo テナントで確認（並列 10・約 11 req/s・計 51 リクエストで発火）。ドキュメントの「100 req/s」は出所不明の推測（❓）に格下げ。

### Added
- `devices.Service.AppleCareCoverages(ctx, deviceID) ([]Coverage, error)`: 端末の AppleCare 保証を全件返す。`GET /v1/orgDevices/{id}/appleCareCoverage` の一覧の応答を `links.next` も辿って取得する。1 台に複数の契約が付く端末でどれを使うか（例: `endDateTime` が最も遅いもの）は呼び出し側が決める。

### Fixed
- `devices.Service.AppleCareCoverage` が常に失敗していた不具合を修正。実 AB の `GET /v1/orgDevices/{id}/appleCareCoverage` は `data` が配列の一覧型（`links.self` と `meta.paging.limit: 100` 付き）で返る（✅実機 2026-10-20。1 件ずつの 2 台で確認。0 件の `[]` と複数件は配列の形からの推測）が、単体（`data` が 1 オブジェクト）として decode していたため `json: cannot unmarshal array into Go struct field SingleResponse[...].data` で必ずエラーになっていた。互換のためシグネチャ（`(*Coverage, error)`）は変えず、内部で `AppleCareCoverages` を呼んで API が返した順の 1 件目へのポインタを返す。**挙動の変更**: 保証が 0 件（`data` が `[]`）のときは `nil, nil` を返す（以前は decode エラー）。呼び出し側は戻り値の nil を確かめること。なお `agreementNumber` / `contractCancelDateTime` は null になりうる（`AppleCareCoverageAttributes` では空文字列）。

## [0.11.0] - 2026-09-15

### Changed
- `docs/apple-business-api-reference.md` を実機結果で更新（#44）。実 AB は Blueprint の全関連への `REPLACE`（PATCH）を拒否することを確認（`apps` / `configurations` / `packages` / `orgDevices` で 403 `FORBIDDEN_ERROR`、demo 2026-09-15。空集合でも同じ）。#36 で記載した「空集合 → 409 MISSING_RESOURCES」は誤りのため訂正した。あわせて記述の出所を ✅実機 / 📄DocC / ❓推測 で区別するプロヴェナンス表記を導入。

### Added
- `livetest` パッケージ（#44）: 実テナントに対する応答期待の網羅検証。`go test -tags livetest ./livetest` で実行し、`AXM_*` 未設定時は skip する（通常の `go test ./...` / CI からは build タグで除外）。

### Removed
- **破壊的変更**: `blueprints.Replace` を削除（#44）。実 AB は Blueprint の全関連への `REPLACE`（PATCH）を拒否する（`apps` / `configurations` / `packages` / `orgDevices` で 403 `FORBIDDEN_ERROR` 確認済み）ため、常に失敗するメソッドだった。関連の集合を変えるには現在値を差分して `AddTo`（POST）/ `RemoveFrom`（DELETE）を適用する。

### Fixed
- `examples/write-test` の MDM サーバ登録用の自己署名証明書を RSA で生成するよう修正（#44）。実機は EC 証明書を 400（`PARAMETER_ERROR.INVALID` "only RSA is supported"）で拒否する。

## [0.10.0] - 2026-09-15

### Changed
- **破壊的変更: `WithMaxRetries(0)` がリトライ無効を意味するように変更**（#35）。従来は 0 以下を無視して既定の 4 回リトライしていたが、`WithMaxRetries(n)`（n ≤ 0）はリトライせず 1 回だけ送信し、最初の失敗（429 等）をそのまま返す。また `WithMaxRetries` を指定した場合は、値にかかわらず `Config.MaxRetries` より優先される（従来は 0 を渡すと `Config.MaxRetries` が使われた）。上位でレート制御を行う場合（429 でキューを止める等）に、SDK 内部のリトライと二重にならないようにするため。
- リトライ時の待ち時間に、`Retry-After` の HTTP-date 形式も反映するように変更（従来は秒数形式のみ）（#35）。
- **挙動の変更: トークン取得に失敗したときのリトライと判定を変更**（#37）。従来はトークンエンドポイントのエラーをネットワークエラーと同じに扱っていたため、GET / PATCH / DELETE は `invalid_client` のように再試行しても直らないエラーでもリトライし、POST は 429 でもリトライしなかった。変更後は、トークン取得の 429 / 5xx は API へのリクエストがまだ送られていないため POST を含む全メソッドでリトライし（`Retry-After` があれば従い、回数は `MaxRetries` に従う）、それ以外のトークンエラーはリトライせずに即座に返す。また `IsRateLimited` / `IsUnauthorized` がトークン取得のエラーにも true を返すようになった（`IsNotFound` / `IsForbidden` / `IsConflict` は従来どおり API のエラーのみ）。

### Added
- `APIError.Header`（レスポンスヘッダー、`json:"-"`）と `APIError.RetryAfter`（`Retry-After` を秒数・HTTP-date の両形式で解釈した値。ヘッダーなし・解釈不能・過去の日時は 0）を追加（#35）。Apple は 429 に `Retry-After` を付けるかを公表していないため、0 の場合は呼び出し側のバックオフに任せる。
- 429 / 5xx でリトライを使い切った場合（またはリトライ無効の場合）も、最後の応答の本文を `APIError.Errors` / `APIError.RawBody` に保持する（#35）。従来はステータスコードのみで、本文は破棄されていた。
- `examples/write-test` に `-replace-empty` を追加。テスト用 Blueprint で空集合の `Replace` を実機で試し、作成時の「中身（apps/packages/configurations）と割り当て先（orgDevices/users/userGroups）が各 1 件以上」という制約（409 `MISSING_RESOURCES` / `MISSING_MEMBERS`）が関連の更新時にもかかるかを確認できる（#36）。
- `applebusiness.TokenError`: トークンエンドポイントが 200 以外を返したときのエラー型（`StatusCode` / `Code`（OAuth の `error`）/ `Description`（`error_description`）/ `RawBody` / `Header` / `RetryAfter`）（#37）。API 呼び出しからは `*url.Error` に包まれて返るため `errors.As` で取り出す。`Client.AccessToken` はそのまま返す。`Error()` の文字列は従来と同じ形式（`applebusiness oauth: token failed (429): invalid_request ...`）。
- `applebusiness.NewTokenSource`: 認証情報ごとにアクセストークンを使い回すためのトークンソース（#38）。`Credentials` を返す関数を受け取り、その関数はトークンの更新時（初回と、以降は約 1 時間に 1 回）だけ呼ばれる。返された `Credentials`（秘密鍵を含む）はそのトークン発行にだけ使い、保持しないため、鍵を暗号化したまま保管して更新時だけ復号できる。認証情報ごとに 1 つ作ってキャッシュし、`WithTokenSource` で各 `Client` に渡す。同時に更新が必要になっても発行は 1 回にまとまる。効くオプションは `WithTokenURL` / `WithHTTPClient` のみ。`Config.Credentials` から作る `NewClient` の既定のトークン発行も、内部で同じ実装を使うように整理（挙動の変更なし）。

### Fixed
- `Config.MaxRetries` が負の値のとき、`Client.Do` がリクエストを 1 回も送らずに `nil` エラーを返していた（`Get` 等がゼロ値のリソースを成功として返していた）不具合を修正（#35）。負の値はリトライ無効（1 回だけ送信）として扱う。0（ゼロ値）は従来どおり既定の 4 回。
- `blueprints.Replace` に空集合（nil を含む）を渡すと、API を呼ばずに成功扱いで返していた問題を修正。`{"data":[]}` を PATCH して関連を空にする（#36）。**挙動の変更**: 関連が空になる置換を Apple が 409 で拒否した場合は、そのエラーを返す（`applebusiness.IsConflict` で判定可）。`AddTo` / `RemoveFrom` の空集合は従来どおり何も送らない。

## [0.9.0] - 2026-09-08

### Added
- **デバイスのリリース対応（Apple Business API 2.4、2026-08-26 追加）**（#33）:
  - `devices.ReleaseDevices`: 組織からデバイスをリリース（`activityType=RELEASE_DEVICES`。`mdmServer` リレーション・metadata 不要）。**破壊的操作**: リリースされたデバイスは組織への登録が解除され、デバイス登録割り当てが削除され、組み込みデバイス管理サービス（Apple MDM）から登録解除され、Blueprint からも削除される。API からの取り消しは不可。
  - activityType 定数 `ActivityReleaseDevices` を追加。

## [0.8.0] - 2026-08-18

### Added
- **デバイス管理サービス移行（MDM migration）対応（Apple Business API 2.3 / Apple School Manager API 1.6、2026-08-12 追加）**。デバイスを消去せずに別のデバイス管理サービスへ移行できる:
  - `devices.AssignWithMdmMigrationDeadline`: デバイスを MDM サーバへ割り当てつつ移行期限付きで移行をスケジュール（`activityType=ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE`）。期限は最大 90 日先（範囲外は 409）。
  - `devices.UpdateMdmMigrationDeadline`: 進行中の移行の期限を変更（`activityType=UPDATE_MDM_MIGRATION_DEADLINE`。`mdmServer` リレーション不要）。
  - `devices.CancelMdmMigration`: 進行中の移行をキャンセル（`activityType=CANCEL_MDM_MIGRATION`。`mdmServer`・metadata 不要）。
  - `devices.ActivityTypeMetadata` 型と activityType 定数 `ActivityAssignWithMdmMigrationDeadline` / `ActivityUpdateMdmMigrationDeadline` / `ActivityCancelMdmMigration` を追加。
- `devices.DeviceAttributes` に API 2.3 の読み取り専用フィールドを追加: `IsMdmMigrationCapable` / `MdmMigrationStatus` / `MdmMigrationDeadlineDateTime`。列挙値定数 `MdmMigrationStatus*`（REQUESTED / STARTED / SUCCESS / FAILED）も追加。
- アクティビティの `status` / `subStatus` 定数を公式ドキュメントの列挙値に合わせて拡充: `StatusStopped` / `StatusFailed`、`SubStatusSubmitted` / `SubStatusPreProcessing` / `SubStatusPending` / `SubStatusProcessing` / `SubStatusPostProcessing` / `SubStatusStopping` / `SubStatusCompletedWithSuccess` / `SubStatusCompletedWithFailure` / `SubStatusCompletedPostProcessingFailed`。

### Deprecated
- `devices.SubStatusCompleted`（`"COMPLETED"`）: 全件成功時の推定値だったが公式列挙に存在しない。`SubStatusCompletedWithSuccess` を使用のこと。

## [0.7.0] - 2026-07-18

### Added
- **`orgunits` パッケージを新設（Apple Business API 2.2、2026-07-15 追加の organizationalUnits）**（#27）。組織単位（OU）は users/userGroups が参照する組織階層エンティティ（`User.roleOuList` の `ouId` / `UserGroup.ouId`）で、people とは管理軸が異なるため専用パッケージとした。読み取り専用:
  - `orgunits.List`: 一覧（`GET /v1/organizationalUnits`、`limit`≤1000、カーソルページング）。
  - `orgunits.Get`: 単体取得（`GET /v1/organizationalUnits/{id}`）。
  - `orgunits.Members`: 所属ユーザーの ID 一覧（`GET /v1/organizationalUnits/{id}/relationships/users`、linkage＝`{type:users,id}`）。
  - 型 `OrganizationalUnit` / `OrganizationalUnitAttributes`（`name` / `description` / `createdDateTime` / `updatedDateTime`）。
- `examples/dump-all`: Organizational Units セクションを追加（読み取り専用の疎通確認）（#27）。
- `examples/write-test`: mdmServers CRUD（API 2.1）の実機スモークテストを追加。自己署名 X.509 証明書をその場で生成して Create→Get→Update→Delete する自己完結方式（デバイス割り当てなし）。既定ドライラン・`-keep` 対応は従来どおり（#25）。

## [0.6.0] - 2026-07-09

### Added
- **`mdmServers` のフル CRUD 対応（Apple Business API 2.1、2026-06-03 追加）**（#23）:
  - `devices.GetMdmServer`: 単体取得（`GET /v1/mdmServers/{id}`。2.0 までは 403 / GET_COLLECTION のみだった）。
  - `devices.CreateMdmServer`: 作成（`POST /v1/mdmServers`）。`serverName` と `serverCertificate`（Base64 X.509）が必須、`enableMdmDisownFlag` は任意。
  - `devices.UpdateMdmServer`: 部分更新（`PATCH /v1/mdmServers/{id}`）。`serverName` / `serverCertificate` / `enableMdmDisownFlag` / `defaultProductFamilies` を個別に変更可（未指定は不変）。
  - `devices.DeleteMdmServer`: 削除（`DELETE /v1/mdmServers/{id}`、204）。割り当てデバイスが残っている場合は削除不可（先に全デバイスの割り当て解除が必要）。
- `devices.MdmServerAttributes` に API 2.1 の新フィールドを追加: `Status` / `DeviceCount` / `EnableMdmDisownFlag` / `DefaultProductFamilies` / `LastConnectedDateTime` / `LastConnectedIP`（#23）。
- `devices.MdmServerCertificate` 型と列挙値定数 `MdmServerStatus*`（ACTIVE / INACTIVE / DELETED）・`MdmProductFamily*`（APPLE_TV / IPAD / IPHONE / IPOD / MAC / VISION / WATCH）を追加（#23）。

## [0.5.0] - 2026-07-07

### Added
- `devices.ListMdmDevices` / `devices.MdmDeviceDetails`: Apple の組み込みデバイス管理サービス（Apple MDM）に登録されたデバイスの一覧・詳細取得（API v2.0 で追加された `GET /v1/mdmDevices` / `GET /v1/mdmDevices/{id}/details`）（#21）。
- `MdmDeviceDetailAttributes` に公式 DocC の全フィールドを反映（`serialNumber` / `osVersion` / `platform` / `meid` / `wifiMacAddress` / `storageFreeCapacity` / `storageTotalCapacity` を追加）（#21）。

## [0.4.1] - 2026-06-17

### Security
- `golang.org/x/oauth2` を v0.21.0 → v0.30.0 に更新し **CVE-2025-22868（GO-2025-3488）** を解消（#9）。Go 1.23 フロアと両立する最新版（v0.31.0+ は Go 1.24 を要求するため見送り）。dependabot の ignore は誤った前提で全更新を止めていたため、`>=0.31.0` のみ skip するよう限定。
- CI を least-privilege 化（workflow レベルで `permissions: contents: read`）し、`govulncheck` ジョブを追加（#13）。

### Changed
- **リトライ方針の変更（#11）**: 非冪等な POST は 429 のみ再試行し、5xx・ネットワークエラーでは再試行せず即エラーを返すように変更（書き込み二重実行の防止）。GET/PATCH/DELETE は従来どおり 429/5xx で再試行。
- **同一オリジン制限（#10）**: `Client` が発行する全リクエスト（`links.next` 追従・リダイレクト含む）の宛先を base URL と同一の scheme+host に制限。違反時はリクエスト送信前にエラー。不正な base URL は `NewClient` が即座にエラーを返す。
- JWT クライアントアサーションの有効期限を 180 日から 10 分に短縮（#12）。毎回新規生成のため公開挙動への影響はなく、漏えい時の再利用窓を縮小。

### Added
- `applebusiness.ErrorObject`: `APIError.Errors` 要素の公開 named type（#16）。
- `APIError.RawBody`: JSON:API 形式でないエラーボディの先頭断片を保持し `Error()` にも表示（#16）。

### Fixed
- レスポンスボディを読み切ってから Close し、keep-alive 接続が再利用されるように（#15）。
- レスポンスボディの読み取りに上限を設定（成功時 32 MiB / エラー時 64 KiB）（#14）。
- `blueprints` の関係名 `rel` を既知の値（`Rel*` 定数）に検証し、不正値はリクエスト送信前にエラー（#14）。
- `auditevents.ListRange` が引数の `url.Values` を変更しないように（#14）。
- `newJTI` が乱数取得エラーを無視しないように（#14）。

## [0.3.2] - 2026-06-03

### Changed
- `README.md` を英語化（pkg.go.dev のトップに表示されるため）。日本語版は持たない。roadmap の古い記述（テスト未・実機検証未）も実態に合わせて更新。

## [0.3.1] - 2026-06-03

### Added
- コミュニティ/運用ファイル: `CONTRIBUTING.md` / `CODE_OF_CONDUCT.md` / Issue・PR テンプレート / Dependabot 設定。
- `devices` / `people` に godoc Example を追加。

### Changed
- 公開シンボル（package / 型 / 関数 / 定数 / フィールド / Example）の doc コメントを **英語化**（pkg.go.dev での可読性向上）。内部の実装コメントは日本語のまま。
- 依存更新（Dependabot）: `golang-jwt/jwt/v5` 5.3.1 / `actions/setup-go` v6 / `actions/checkout` v6。最低 Go は **1.23 を維持**（`golang.org/x/oauth2` 0.22+ と `golangci/golangci-lint-action` v7+ は要件が上がるため `dependabot.yml` で ignore）。

## [0.3.0] - 2026-06-03

### Added
- `Client.AccessToken()`（認証単体の疎通確認用）。
- `auditevents`: 残りの `eventData` 型を追加（`AccountRoleLocation`/`AccountRoleLocationChanged`/`ApiAccountRoleLocationChanged`/`ApiAccountKey`/`ApiAccountNameChanged`）＋ `AuditEventType` 定数33種。
- `examples/write-test`: 全書き込みAPIを安全に試すCLI（既定ドライラン、実行は `-yes`）。Configuration を先に作成し、その無害な Web クリップ Configuration を Blueprint の中身に流用。Blueprint は実機仕様（中身＋割り当て先の両カテゴリ必須）に対応し、割り当て先は userGroups→users の順で1件のみ一時付与（デバイス直接割り当ては回避）して最後に削除。割り当て(assign)はオプトイン＋復元。
- 各ドメインパッケージの単体テスト（`devices`/`people`/`apps`/`blueprints`/`configurations`/`auditevents`、`httptest`・テーブル駆動）。
- `devices.MdmServerDeviceList(serverID)`: MDMサーバ割り当て済みデバイスを relationships のID→各 `orgDevices/{id}` 個別取得でフル取得（related は `GET_RELATED` 不可のため）。
- `auditevents.ListRange(start, end, q)`: 必須の `filter[startTimestamp]`/`filter[endTimestamp]` を付与して取得。
- `examples/smoke-test`: 実トークンでトークン取得＋読み取りAPIを確認するCLI。
- `examples/dump-all`: 全カテゴリの読み取り専用エンドポイントを順に叩き、生レスポンスを標準出力するCLI（`-limit`/`-only`/`-json`）。

### Changed
- `auditevents`: 識別子を Go 命名規約に合わせ `Api*` → `API*` にリネーム（型 `APIAccountKey`/`APIAccountNameChanged`/`APIAccountRoleLocationChanged`、定数 `TypeAPIAccount*`、フィールド `APIAccountRoleLocationList`）。golangci-lint(revive var-naming) 対応で、JSON タグ・定数値・API のキー名は不変。

### Verified
- `COMPLETED_WITH_ERROR` の一因が「同一 MDM サーバへの再割り当て」であることを確認（状態不変・エラー計上）。docs に注記。
- 割り当てアクティビティの実値を確認: `status` `IN_PROGRESS`→`COMPLETED`、`subStatus` `COMPLETED_WITH_ERROR`（部分失敗）、`downloadUrl` に CSV ログ。
- 監査イベントの実応答が共通エンベロープ＋`eventData<Event>`（例 `eventDataApiAccountCreatedWithKey:{keyId}`）と一致。`filter[...]` のパーセントエンコード送信も実機で受理を確認。
- `mdmServers/{id}/relationships/devices` は linkage（type=orgDevices のID）。related `…/devices` は `GET_RELATED` 不可（実APIで確認）。フル属性は `orgDevices/{id}` を個別取得。
- `mdmServers` は GET_COLLECTION のみ（単体 GET は 403）。`ListMdmServers` のコメントと docs に反映。
- `auditEvents` は `filter[startTimestamp]` が必須（実APIで確認）。`List` のドキュメントと `ListRange` に反映。
- OAuth フロー（token端点・aud・iss・ES256・scope・有効期限）を Apple の公開フローと実アサーションで確認し、コメント/ROADMAP を更新。
- 書き込み4 API を実トークンで確認（`examples/write-test -yes` が 6/6 成功）。判明した実機仕様を docs に反映:
  - Configuration の `configurationProfile` は **Base64 ではなく生 .mobileconfig XML**（Base64 は 400 `plist type mismatch`）。`PayloadContent` は非空必須。
  - Blueprint 作成は「中身(apps/packages/configurations)」と「割り当て先(orgDevices/users/userGroups)」を**両カテゴリ最低1つずつ必須**（`reference.md` の「relationships 任意」を訂正）。
  - Blueprint の `name` はスペース・括弧不可（英数字・ハイフン等のみ）。Configuration の `name` は許容。

## [0.2.0] - 2026-06-01

### Added
- `NewClient` に Functional Options を追加: `WithBaseURL` / `WithTokenURL` / `WithMaxRetries` / `WithUserAgent` / `WithHTTPClient`（`NewClient(cfg)` は後方互換）。
- 型付きエラー判定: `IsNotFound` / `IsRateLimited` / `IsUnauthorized` / `IsForbidden` / `IsConflict`。
- `ListSeq[A]`（Go 1.23 range-over-func）による遅延ページング。全件をメモリに展開しない。
- コアの単体テスト（`net/http/httptest`）と Example、CI（gofmt / vet / build / test -race / golangci-lint）。
- データ型リファレンス `docs/apple-business-api-datatypes.md`（列挙・属性・オブジェクト・監査を DocC から集約）。

### Changed
- `examples/write-test`: ドライランでも認証（トークン取得）を確認して `✓ token acquired` を表示し、`DRY RUN` と明示。中断と誤解されやすい環境変数の文言を削除。
- `examples/assign-devices`: `-activity <id>`（既存アクティビティの状態確認/結果取得、書き込みなし）と `-save-results <path>`（結果CSVを `downloadUrl` から取得して保存）を追加。
- `PollActivity` の終了判定を実値に合わせて変更（`IN_PROGRESS` 等の処理中以外を終了とみなす）。status/subStatus 定数を追加。
- `examples/assign-devices`: 安全版に刷新（既定ドライラン＋現状プレビュー、実行は `-yes`、`-server`/`-devices` フラグ、完了ポーリング）。
- 監査イベント `auditevents.Attributes` を「共通エンベロープ + イベント固有 `eventData`」モデルへ。`Payload(&v)` を追加。
- 各リソースの `Attributes` を公式 DocC と全フィールド一致（`devices` に `releaserEntityType`/`releaserId`、`AppleCareCoverage` の `status`、`MdmDevice`/`MdmDeviceDetail` 追加 等）。
- `people` の `UserGroup` 属性キーを `groupType` → `type`（`UserGroupType`）に修正。
- 列挙値を各パッケージで定数化（`apps.OSIOS`, `devices.EraseStatusErased`, `configurations.PlatformVisionOS` 等）。
- リトライ枯渇時の戻り値を `*APIError`（ステータス付き）に統一（型付き判定が効くように）。
- `go.mod` を Go 1.23 に更新（`iter` 利用のため）。

## [0.1.0]
- 初期リリース: `applebusiness` コア（OAuth2 ES256 / リトライ / ページング / JSON:API / 汎用ヘルパ）、
  `devices` / `people` / `apps` / `blueprints` / `configurations` / `auditevents`、examples、`v0.1.0` タグ。

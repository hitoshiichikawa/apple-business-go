# Apple Business API — データ型リファレンス（公式 DocC 確認済み）

出典: `developer.apple.com/documentation/applebusinessapi`（JSレンダリングのため DocC データを取得して確認）。
本書は開発時の参照用。型は JSON:API 表記、`!` は必須、`[T]` は配列、`byte` は Base64 エンコード文字列、`date-time` は ISO8601。

カテゴリ件数（📄 API 2.6 時点、2026-10-08 確認。2026-10-14 に全 310 ページを再取得して SDK のフィールド・列挙・エンドポイントと機械照合し、差分なしを確認）: Objects and Data Types 71 / Type Aliases 25 / Dictionaries 107（監査イベント機構 103 ＋ `ActivationLockStatus` / `ActivityTypeMetadata` / `MdmServerCreateRequest` / `MdmServerUpdateRequest`）。

カテゴリ件数（📄 API 2.9 時点、2026-12-09 確認）: Objects and Data Types 93 / Type Aliases 29 / Dictionaries 113。DocC のエンドポイント 67 件（パス 43 種）を SDK の文字列リテラルと機械照合し、SDK に無いのは `POST /v1/mdmCommandExecutions` / `GET /v1/mdmCommandExecutions/{id}`（デバイス管理コマンド）だけだった（その後 #68 で対応）。2.9 ではフィールド・列挙の全件照合は行っておらず、mdmDevices 系（一覧・詳細・絞り込み・`InstalledApp`・`Platform`・`ProductFamily`）だけを個別の JSON で確定した。

> **API 2.9 の差分**（📄 changelog 2026-12-08）: デバイス管理コマンドの実行（`mdmCommandExecutions`。SDK は `devices.ExecuteMdmCommand` ほか）、`GET /v1/mdmDevices` の絞り込み、mdmDevices の一覧・詳細の新属性（`storageFreeCapacity` / `storageTotalCapacity` は非推奨化）。

> **API 2.5 / 2.6 の差分**: 📄 API changelog（developer.apple.com、2026-11-06 確認）では、**2.5（ASM API 1.7、2026-09-15）** で Activation Lock ステータス取得（`ActivationLockStatus` / `ActivationLockType`）、**2.6（2026-09-24）** で監査イベントの拡充（`AuditEventType` 33→50 種、`AuditEventIdpVendorName` / `AuditEventIdpProtocol` 新設、`AuditEventCategory` / `AuditEventSubjectType` に値追加）。Apple Business リリースノートでの掲載日はそれぞれ 2026-09-16 / 2026-09-23。DocC の「Introduced in 2.6」注記は既存型にも付くため版の判定には使えず、上記の版は changelog に基づく（以前は 2.5 / 2.6 の切り分けを ❓未確認としていた）。

---

## 1. Type Aliases（列挙値）— 29件（API 2.8 で `WebhookEventType`、API 2.9 で `Platform` / `ProductFamily` / `MdmCommandType` が追加）

| 型 | 値 |
|---|---|
| `OrgDeviceActivityType` | `ASSIGN_DEVICES`, `UNASSIGN_DEVICES`, `ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE`（API 2.3+）, `UPDATE_MDM_MIGRATION_DEADLINE`（API 2.3+）, `CANCEL_MDM_MIGRATION`（API 2.3+）, `RELEASE_DEVICES`（API 2.4+） |
| `MdmMigrationStatus`（API 2.3+） | `REQUESTED`, `STARTED`, `SUCCESS`, `FAILED` |
| `SupportedOS` | `SUPPORTED_OS_UNSPECIFIED`, `SUPPORTED_OS_IPADOS`, `SUPPORTED_OS_IOS`, `SUPPORTED_OS_MACOS`, `SUPPORTED_OS_TVOS`, `SUPPORTED_OS_WATCHOS`, `SUPPORTED_OS_VISIONOS` |
| `AppleCareCoverageStatus` | `ACTIVE`, `INACTIVE` |
| `AppleCareCoveragePaymentType` | `ABE_SUBSCRIPTION`, `PAID_UP_FRONT`, `SUBSCRIPTION`, `NONE` |
| `UserStatus` | `NEW`, `RELEASED`, `ACTIVE`, `DEACTIVATED`, `LOCKED`, `LOCKED_FOR_SHARED_IPAD` |
| `UserPhoneNumberType` | `WORK`, `HOME`, `MOBILE` |
| `UserGroupStatus` | `ACTIVE` |
| `UserGroupType` | `STANDARD`, `SMART` |
| `BlueprintStatus` | `ACTIVE`, `TO_BE_DELETED` |
| `ConfigurationType` | `AIR_DROP`, `AIR_PRINT`, `APP_ACCESS`, `APPLE_INTELLIGENCE_SIRI`, `APPLICATION_LAYER_FIREWALL`, `AUTHENTICATION_SCREEN_LOCK`, `CERTIFICATE`, `CONFERENCE_ROOM_DISPLAY`, `CONTENT_CACHING`, `CUSTOM_PROFILE`, `CUSTOM_SETTING`, `DATA_MANAGEMENT`, `ENERGY_SAVER`, `FILE_VAULT`, `GATE_KEEPER`, `ICLOUD`, `LOGIN_WINDOW`, `MEDIA_MANAGEMENT`, `SOFTWARE_UPDATE`, `VPN`, `WEB_CLIP`, `WEB_FILTER`, `WIFI` |
| `ConfigurationPlatform` | `PLATFORM_MACOS`, `PLATFORM_IOS`, `PLATFORM_TVOS`, `PLATFORM_VISIONOS` |
| `Platform`（API 2.9+） | `PLATFORM_MACOS`, `PLATFORM_IOS`, `PLATFORM_TVOS`, `PLATFORM_VISIONOS`（`filter[platform]` の値。SDK は `devices.Platform*`。✅ `MdmDeviceDetail.platform` の値はこれではなくモデル識別子だった） |
| `ProductFamily`（API 2.9+） | `PRODUCT_FAMILY_UNKNOWN`, `PRODUCT_FAMILY_IPAD`, `PRODUCT_FAMILY_IPOD`, `PRODUCT_FAMILY_IPHONE`, `PRODUCT_FAMILY_APPLE_TV`, `PRODUCT_FAMILY_MAC`, `PRODUCT_FAMILY_WATCH`, `PRODUCT_FAMILY_VISION`（mdmDevices の `productFamily` と `filter[productFamily]`。SDK は `devices.MdmDeviceProductFamily*`） |
| `MdmCommandType`（API 2.9+） | `DEVICE_LOCK`, `ERASE_DEVICE`, `CLEAR_PASSCODE`, `SET_RECOVERY_LOCK`, `ROTATE_FILE_VAULT_KEY`, `SET_FIRMWARE_PASSWORD`, `ENABLE_LOST_MODE`, `DISABLE_LOST_MODE`, `PLAY_LOST_MODE_SOUND`（デバイス管理コマンドの実行 `POST /v1/mdmCommandExecutions`。SDK は定数 `devices.MdmCommand*`。各値の対象・前提は [reference.md](./apple-business-api-reference.md) §3.7） |
| `DeviceEraseStatus` | `NOT_ERASED`, `ERASED`（✅ demo 2026-12-15: `ERASE_DEVICE` の前後とも `NOT_ERASED`。消去の途中は詳細が 404 で、`ERASED` は未観測） |
| `DeviceLockStatus` | `LOCKED`, `UNLOCKED` |
| `LostModeStatus` | `ENABLED`, `DISABLED` |
| `ActivationLockType`（API 2.5+） | `MDM`（デバイス管理サービスによるロック）, `USER`（個人の Apple Account へのロック）, `NONE`（未ロック） |
| `AuditEventActorType` | `USER`, `API_USER`, `SYSTEM` |
| `AuditEventSubjectType` | `ORGANIZATION`, `USER`, `LOCATION`, `DEVICE`, `COLLECTION`, `DEVICE_MANAGEMENT_SETTING`, `SUBSCRIPTION`, `DOMAIN`, `API_USER`, `ROLE`（API 2.6+）, `IDP`（API 2.6+）, `INVITATION`（API 2.6+）, `WEBHOOK`（API 2.8+） |
| `AuditEventCategory` | `ORGANIZATION`, `ACCOUNT_ACTIVITY`, `DEVICE_INVENTORY`, `PURCHASING`, `DEVICE_MANAGEMENT`, `ACCESS_MANAGEMENT`（API 2.6+）, `WEBHOOK_ACTIVITY`（API 2.8+）。※ ✅ 実機は `DEVICE_ASSIGNED_TO_SERVER` で DocC に無い `DEVICE_ACTIVITY` を返した（2026-06 観測）。未知の値を前提に扱うこと |
| `AuditEventOutcome` | `SUCCESS`, `FAILURE` |
| `AuditEventPurchaseSourceType` | `APPLE`, `MANUALLY_ADDED`, `RESELLER` |
| `AuditEventReleaseEntityType` | `USER`, `MDM`, `RESELLER`, `API`, `REPLACEMENT` |
| `AuditEventIdpVendorName`（API 2.6+） | `GOOGLE`, `MICROSOFT`, `MICROSOFT_OIDC`（OpenID Connect の Microsoft）, `GENERIC_IDP`（汎用/カスタム IdP） |
| `AuditEventIdpProtocol`（API 2.6+） | `OIDC`, `SAML` |
| `WebhookEventType`（API 2.8+） | `ORG_DEVICE_ATTRIBUTE_CHANGED`, `ORG_DEVICE_ATTRIBUTE_MIGRATION_DETAILS_CHANGED`, `ORG_DEVICE_RELATIONSHIP_ASSIGNED_SERVER_CHANGED`, `ORG_DEVICE_RELATIONSHIP_WARRANTY_CHANGED`（Webhook が購読できるイベント。ping は含まない） |
| `AuditEventType` | §4.2 を参照（53種。API 2.6 で 17 種、API 2.8 で 3 種追加） |

---

## 2. リソース属性（Attributes）— フィールド定義

各リソースは `{ type, id, attributes, links, relationships? }`。以下は `attributes` の中身。

### OrgDevice.Attributes（`/v1/orgDevices`）
`addedToOrgDateTime`(date-time), `releasedFromOrgDateTime`(date-time), `color`(string), `deviceCapacity`(string),
`deviceModel`(string), `eid`(string), `imei`([string]), `meid`([string]), `wifiMacAddress`(string),
`bluetoothMacAddress`(string), `ethernetMacAddress`([string]), `orderDateTime`(date-time), `orderNumber`(string),
`partNumber`(string), `productFamily`(string), `productType`(string), `purchaseSourceType`(string),
`purchaseSourceId`(string), `serialNumber`(string), `status`(string), `updatedDateTime`(date-time),
`releaserEntityType`(string), `releaserId`(string),
`isMdmMigrationCapable`(boolean, API 2.3+), `mdmMigrationStatus`(MdmMigrationStatus, API 2.3+),
`mdmMigrationDeadlineDateTime`(date-time, API 2.3+)
> 移行系フィールド（API 2.3、2026-08-12）: `isMdmMigrationCapable`＝移行可否、`mdmMigrationStatus`／`mdmMigrationDeadlineDateTime` は移行リクエスト済みの場合のみ設定される。
> 📄 一覧の絞り込みクエリ（API 2.7+ / ASM 1.8+、2026-10-29）: `filter[serialNumber]` / `filter[orderNumber]` / `filter[productFamily]`（`Mac` `iPhone` `iPad` `iPod` `AppleTV` `Watch` `Vision`）/ `filter[purchaseSourceType]`（`APPLE` `RESELLER` `MANUALLY_ADDED`）/ `filter[status]`（`ASSIGNED` `UNASSIGNED`）は複数値をカンマ区切り。`filter[addedToOrgDateTime]` / `filter[orderDateTime]` は値の指定に加え `[GT]` `[GTE]` `[LT]` `[LTE]` の範囲指定が可能。ほかに `fields[orgDevices]`、`limit`（≤1000）、`cursor`。SDK は `devices.ListFiltered` / `DeviceFilter`（定数 `ProductFamily*` / `PurchaseSourceType*` / `DeviceStatus*`）。

### MdmDevice.Attributes（`/v1/mdmDevices`）
> Apple の組み込みデバイス管理サービス（Apple MDM）に登録されたデバイス。`GET /v1/mdmDevices`（クエリ: `fields[mdmDevices]`, `limit`（≤1000）, `cursor`, API 2.9 の `filter[...]`）で一覧取得。SDK は `ListMdmDevices` / `ListMdmDevicesFiltered`（`MdmDeviceFilter`）。✅ ID はシリアル番号（demo 2026-12-09）。
`deviceName`(string), `enrolledUserId`(string), `productFamily`(string), `serialNumber`(string),
`model`(string, API 2.9+。モデル識別子), `deviceCapacity`(string, API 2.9+。表示用), `installedAppCount`(integer, API 2.9+)
> 📄 `installedAppCount` は `fields[mdmDevices]` に含めたときだけ返る。✅ 含めないと `null`、含めると整数（demo 2026-12-09）。`fields[mdmDevices]` を指定すると**指定した属性だけ**が返る（✅ `installedAppCount` だけを指定すると他の属性は消える）。指定できる値（📄）: `serialNumber` `deviceName` `productFamily` `enrolledUserId` `details`（関連）`model` `deviceCapacity` `installedAppCount`。SDK の `MdmDeviceFilter.IncludeInstalledAppCount` は、base に `fields[mdmDevices]` が無ければこの全値を、あれば `installedAppCount` を追加して送る。
> ✅ `productFamily` は `PRODUCT_FAMILY_IPHONE` の形（demo 2026-12-09。`filter[productFamily]` の値と同じ表記で、orgDevices の `iPhone`、mdmServers の `IPHONE` とも異なる）。SDK 定数は `MdmDeviceProductFamily*`。`model` は `iPhone13,2`、`deviceCapacity` は `64GB` の形。
> ✅ DocC に無い `modelName` / `osVersion` / `platform` も応答に含まれる（demo 2026-12-09 ではすべて `null`。❓ 型は不明なため SDK の構造体には入れていない）。

### MdmDeviceDetail.Attributes（`/v1/mdmDevices/{id}/details`）
> `GET /v1/mdmDevices/{id}/details`（クエリ: `fields[mdmDeviceDetails]`）で取得。SDK は `MdmDeviceDetails` / `MdmDeviceDetailsWithInstalledApps`。
`bluetoothMacAddress`(string), `deviceEraseStatus`(DeviceEraseStatus), `deviceLockStatus`(DeviceLockStatus),
`deviceModel`(string), `deviceName`(string), `ethernetMacAddress`(string), `imei`([string]),
`isFileVaultEnabled`(boolean), `isFirewallEnabled`(boolean), `lastCheckInDateTime`(date-time),
`lostModeStatus`(LostModeStatus), `meid`([string]), `osVersion`(string), `platform`(string),
`serialNumber`(string), `storageFreeCapacity`(integer, GB。**API 2.9 で非推奨**→`availableDeviceCapacityInBytes`),
`storageTotalCapacity`(integer, GB。**API 2.9 で非推奨**→`deviceCapacityInBytes`), `wifiMacAddress`(string),
`udid`(string, 2.9+), `buildVersion`(string, 2.9+), `isSupervised`(boolean, 2.9+), `isAppleSilicon`(boolean, 2.9+),
`isMultiUser`(boolean, 2.9+), `isSystemIntegrityProtectionEnabled`(boolean, 2.9+), `isUserApprovedMdm`(boolean, 2.9+),
`isDeclarativeManagementEnabled`(boolean, 2.9+), `lastEnrollment`(date-time, 2.9+), `deviceCapacityInBytes`(int64, 2.9+),
`availableDeviceCapacityInBytes`(int64, 2.9+), `installedApps`([InstalledApp], 2.9+。最大 100 件)
> 📄 `installedApps` は `fields[mdmDeviceDetails]` に含めたときだけ返る。`fields` を指定すると指定した属性だけが返るため、SDK の `MdmDeviceDetailsWithInstalledApps` は DocC の全 30 属性を並べて送る。✅ 全属性を並べた応答は既定の応答と同じ属性を返す（demo 2026-12-09）。❓ アプリが入った端末が demo に無く、`installedApps` は `null` しか観測できていない（要素の形は 📄 のみ）。
> ✅ 観測値（demo 2026-12-09、iPhone）: `platform` は**モデル識別子**（`iPhone13,2`）で、`Platform` 列挙（`PLATFORM_IOS` 等）ではない。`deviceModel` / `deviceName` は `iPhone`（一覧の `deviceName` は `iPhone 12` で、出所が異なるとみられる ❓）。`isAppleSilicon` / `meid` / `installedApps` は `null` になりうる（SDK ではゼロ値）。`lastEnrollment` は小数 7 桁（`2026-10-03T08:45:49.8727721Z`）。容量は 10 進の GB（`deviceCapacityInBytes` = 64000000000、`storageTotalCapacity` = 64）。
- 📄 `InstalledApp`: `bundleId`(string, 必須), `appName`(string。カスタム／社内アプリでは null), `appVersion`(string), `installState`(string), `updateAvailable`(boolean)。SDK は `devices.InstalledApp`。

#### mdmDevices の絞り込み（API 2.9+、2026-12-08）
> 📄 `GET /v1/mdmDevices` のクエリ（DocC）。複数値はカンマ区切り。SDK は `MdmDeviceFilter`（`ListMdmDevicesFiltered` / `Query`）。
- 値の一致: `filter[serialNumber]` / `filter[deviceName]` / `filter[productFamily]`（`PRODUCT_FAMILY_UNKNOWN` `_IPAD` `_IPOD` `_IPHONE` `_APPLE_TV` `_MAC` `_WATCH` `_VISION`）/ `filter[modelName]`（マーケティング名）/ `filter[model]`（モデル識別子）/ `filter[platform]`（`PLATFORM_MACOS` `PLATFORM_IOS` `PLATFORM_TVOS` `PLATFORM_VISIONOS`）/ `filter[deviceCapacity]` / `filter[enrollmentType]`（`ORGO` `UAORGO` `BYOD`。大文字小文字を区別。意味は DocC に記載なし）/ `filter[udid]` / `filter[buildVersion]` / `filter[osVersionIsRelease]`
- 真偽値: `filter[isSupervised]` / `filter[isAppleSilicon]` / `filter[isMultiUser]` / `filter[isSystemIntegrityProtectionEnabled]` / `filter[isFirewallEnabled]` / `filter[isFileVaultEnabled]`（SDK は `BoolFilter`: `FilterTrue` / `FilterFalse`。✅ `true` / `TRUE` はどちらも受け付けられた）
- 範囲指定あり（値の指定に加え `[GT]` `[GTE]` `[LT]` `[LTE]`）: `filter[osVersion]` / `filter[appVersion]`（SDK は `VersionFilter`）、`filter[lastCheckIn]` / `filter[lastEnrollment]`（`TimeFilter`、UTC の RFC 3339）、`filter[availableDeviceCapacityInBytes]` / `filter[deviceCapacityInBytes]`（`CapacityFilter`）
- インストール済みアプリ: `filter[bundleId]` / `filter[appName]` / `filter[appVersion]`
- ✅ 実機（demo 2026-12-09、Apple MDM 登録の iPhone 9 台）: `filter[serialNumber]` / `filter[platform]=PLATFORM_IOS`（9 台）/ `filter[productFamily]`（`_IPHONE` で 9 台、`_MAC` で 0 台）/ `filter[enrollmentType]=ORGO`（9 台）/ `filter[deviceCapacity]=128GB`（該当 3 台すべて）/ `filter[lastCheckIn][GTE]` に 10 年後（0 台）は期待どおり。
- ⚠️ ✅ 実機（同上）: **端末が報告する値の絞り込みは、最近チェックインした端末にしか一致しなかった**。`filter[isSupervised]=true` は 3 台、`false` は 0 台（詳細では 9 台とも `isSupervised: true`）。`filter[osVersion][GTE]=26`（9 台とも 26 以上）と `filter[lastCheckIn][GTE]` に 5 年前を渡しても同じ 3 台。`filter[deviceCapacityInBytes][GTE]=100000000000` は 128GB の 3 台のうち 1 台。一致した 3 台は最終チェックインが 2026-11-15 以降、外れた 6 台は 2026-10-28 以前。❓ 原因は不明（2.9 の検索用データが、その後に報告した端末の分しか無いと推測）。これらの属性で絞った一覧は完全とは限らない。
- ⚠️ ✅ 実機（同上）: `filter[model]=iPhone14,4` は 0 台（該当端末が 3 台ある）。❓ 値のカンマで区切られているとみられ、モデル識別子では一致させられない。

### MdmServer.Attributes（`/v1/mdmServers`＝Device Management Services）
> **API 2.1（2026-06-03）でフル CRUD 化**: `GET /v1/mdmServers/{id}`（単体取得。2.0 までは 403 だった）/ `POST /v1/mdmServers`（作成、201）/ `PATCH /v1/mdmServers/{id}`（部分更新、200）/ `DELETE /v1/mdmServers/{id}`（204。**割り当てデバイスが残っていると削除不可**）。SDK は `GetMdmServer` / `CreateMdmServer` / `UpdateMdmServer` / `DeleteMdmServer`。
> 作成は `serverName`(string!) + `serverCertificate`(MdmServerCertificate!) が必須、`enableMdmDisownFlag`(boolean) は任意。更新はすべて任意で、加えて `defaultProductFamilies`([MdmServerProductFamily]) を変更可。
> `MdmServerCertificate`: `name`(string!)＝ファイル名, `data`(string!)＝Base64 の X.509 証明書。
> 割り当てデバイス: `GET /v1/mdmServers/{id}/relationships/devices` のみ可（linkage＝`{type:orgDevices,id}` のID一覧）。related の `GET /v1/mdmServers/{id}/devices` は **`GET_RELATED` 不可（403, allowed: GET_RELATIONSHIP）**。フル属性は各 `orgDevices/{id}` を個別取得。SDK は `MdmServerDevices`（ID）/ `MdmServerDeviceList`（ID→個別Getでフル）。
`createdDateTime`(date-time), `defaultProductFamilies`([MdmServerProductFamily]), `deviceCount`(integer, RO),
`enableMdmDisownFlag`(boolean), `lastConnectedDateTime`(date-time, RO), `lastConnectedIp`(string, RO),
`serverName`(string), `serverType`(string, RO), `status`(MdmServerStatus, RO), `updatedDateTime`(date-time)
> 列挙値 — `MdmServerStatus`: `ACTIVE` | `INACTIVE` | `DELETED` / `MdmServerProductFamily`: `APPLE_TV` | `IPAD` | `IPHONE` | `IPOD` | `MAC` | `VISION` | `WATCH`

### OrgDeviceActivity.Attributes（`/v1/orgDeviceActivities`）
`createdDateTime`(date-time), `status`(string), `subStatus`(string), `completedDateTime`(date-time), `downloadUrl`(string)
> 公式列挙 — `status`: `COMPLETED` | `IN_PROGRESS` | `STOPPED` | `FAILED` / `subStatus`: `SUBMITTED` | `PRE_PROCESSING` | `PENDING` | `PROCESSING` | `POST_PROCESSING` | `STOPPING` | `COMPLETED_WITH_SUCCESS` | `COMPLETED_WITH_ERROR` | `COMPLETED_WITH_FAILURE` | `COMPLETED_POST_PROCESSING_FAILED`。
> 観測値（実API）: `status` は `IN_PROGRESS`→`COMPLETED`（部分失敗でも COMPLETED）。`subStatus` は `COMPLETED_WITH_ERROR`（一部失敗。`downloadUrl` の CSV に明細）。
> 作成リクエストの `attributes` には `activityType`(OrgDeviceActivityType!) に加え、移行系では `activityTypeMetadata`(ActivityTypeMetadata) を指定（API 2.3+）。`ActivityTypeMetadata`: `mdmMigrationDeadlineDateTime`(date-time)＝移行完了期限（最大 90 日先）。`UPDATE_MDM_MIGRATION_DEADLINE` / `CANCEL_MDM_MIGRATION` / `RELEASE_DEVICES` では `mdmServer` リレーションを指定しない。
> `RELEASE_DEVICES`（API 2.4+、2026-08-26）は組織からデバイスをリリースする破壊的操作: 組織への登録が解除され、デバイス登録割り当てが削除され、組み込みデバイス管理サービス（Apple MDM）から登録解除され、Blueprint からも削除される。
> `COMPLETED_WITH_ERROR` の代表例: **既に同じ MDM サーバへ割り当て済みのデバイスを再割り当て**した場合（状態は変わらずエラー計上）。事前に `assignedServer` で現在の割り当て先を確認すると無駄なエラーを避けられる。

### AppleCareCoverage.Attributes
`status`(AppleCareCoverageStatus), `paymentType`(AppleCareCoveragePaymentType), `description`(string),
`startDateTime`(date-time), `endDateTime`(date-time), `isRenewable`(boolean), `isCanceled`(boolean),
`contractCancelDateTime`(date-time), `agreementNumber`(string)
> ✅ 実機（2026-10-20）: `agreementNumber` と `contractCancelDateTime` は **null になりうる**（SDK の `AppleCareCoverageAttributes` では空文字列に落ちる）。
> 要素の `id` は契約番号（`agreementNumber` と同じ値）かシリアル番号。`GET /v1/orgDevices/{id}/appleCareCoverage` の応答は単体ではなく `data` が配列の一覧型（`meta.paging.limit` 100）。

### ActivationLockStatus.Attributes（`/v1/orgDevices/{id}/activationLockStatus`、API 2.5）
> 📄 **API 2.5（ASM API 1.7、2026-09-15）で追加**。`GET /v1/orgDevices/{id}/activationLockStatus`（クエリ: `fields[activationLockStatus]`＝`isLocked`, `lockType`）→ `ActivationLockStatusResponse`。
> `data.type`＝`activationLockStatus`、`data.id`＝デバイスのシリアル番号。組織が管理していないシリアルは 404。SDK は `devices.ActivationLockStatus`。
> `OrgDevice.Relationships` にも `activationLockStatus` が追加された（`assignedServer` / `appleCareCoverage` と同列。relationships 専用エンドポイントは DocC に無い）。
> 📄 注記: デバイスが管理対象として無効な internal-only のロック状態を報告した場合、予期しないサーバーエラーで失敗することがある。
> ✅ 実機（demo, 2026-10-14, `livetest`）: 管理下デバイスで `isLocked=false` / `lockType="NONE"`、未管理シリアルは 404 を確認。📄 Apple School Manager API では 1.7 で提供。
`isLocked`(boolean), `lockType`(ActivationLockType: `MDM` | `USER` | `NONE`。`isLocked` が true のときのロック種別)

### User.Attributes（`/v1/users`）
`firstName`(string), `middleName`(string), `lastName`(string), `status`(UserStatus), `managedAppleAccount`(string),
`isExternalUser`(boolean), `roleOuList`([UserRoleOuMapping]), `email`(string), `employeeNumber`(string),
`costCenter`(string), `division`(string), `department`(string), `jobTitle`(string),
`phoneNumbers`([UserPhoneNumber]), `startDateTime`(date-time), `createdDateTime`(date-time), `updatedDateTime`(date-time)

### UserGroup.Attributes（`/v1/userGroups`）
`ouId`(string), `name`(string), `type`(UserGroupType), `totalMemberCount`(integer), `status`(UserGroupStatus),
`createdDateTime`(date-time), `updatedDateTime`(date-time)

### OrganizationalUnit.Attributes（`/v1/organizationalUnits`＝組織単位、API 2.2）
> **API 2.2（2026-07-15）で追加**（読み取り専用）。OU は users/userGroups が参照する組織階層エンティティ（`User.roleOuList` の `ouId` / `UserGroup.ouId`）。
> `GET /v1/organizationalUnits`（一覧、`limit`≤1000、カーソルページング）/ `GET /v1/organizationalUnits/{id}`（単体）/ `GET /v1/organizationalUnits/{id}/relationships/users`（所属ユーザーの ID linkage＝`{type:users,id}`、ページング）。related の `…/users` は無く relationships のみ。SDK は `orgunits.List` / `Get` / `Members`。
`name`(string), `description`(string), `createdDateTime`(date-time), `updatedDateTime`(date-time)

### App.Attributes（`/v1/apps`）
`name`(string), `bundleId`(string), `version`(string), `supportedOS`([SupportedOS] = 配列), `isCustomApp`(boolean),
`appStoreUrl`(string), `websiteUrl`(string)

### Package.Attributes（`/v1/packages`）
`name`(string), `url`(string), `hash`(string), `bundleIds`([string]), `description`(string), `version`(string),
`createdDateTime`(date-time), `updatedDateTime`(date-time)

### Blueprint.Attributes（`/v1/blueprints`）
`name`(string), `description`(string), `status`(BlueprintStatus), `appLicenseDeficient`(boolean),
`createdDateTime`(date-time), `updatedDateTime`(date-time)

### Configuration の attributes（`/v1/configurations`）
- `ConfigurationCommon`: `type`(ConfigurationType!), `name`(string), `configuredForPlatforms`([ConfigurationPlatform]),
  `createdDateTime`(date-time), `updatedDateTime`(date-time)
- `ConfigurationCustomSetting`（CUSTOM_SETTING）: 上記 + `customSettingsValues`(CustomSettingsValues)
- `CustomSettingsValues`: `configurationProfile`(.mobileconfig の中身＝**生 XML 文字列**), `filename`(string)
  - ⚠️ DocC スキーマは `byte`(Base64) と表記するが、**実機は生 XML をそのまま要求**（Base64 化すると 400 `plist type mismatch`）。
    `PayloadContent` も**非空必須**（空配列は 400）。`examples/write-test` で確認。

### Webhook.Attributes（`/v1/webhooks`、API 2.8）
> 📄 **API 2.8（2026-11-04）で追加**。`name`(string), `enabled`(boolean), `eventTypes`([WebhookEventType]), `url`(uri), `createdDateTime`(date-time), `updatedDateTime`(date-time)。作成・更新では加えて `secret`(string) を送る（作成時は `name` / `enabled` / `eventTypes` / `secret` / `url` がすべて必須、更新時はすべて任意）。**`secret` は書き込み専用で応答には含まれない**。`relationships.deliveries` あり。SDK は `webhooks.Webhook`。

### WebhookDelivery.Attributes（`/v1/webhooks/{id}/deliveries`、API 2.8）
> 📄 `createdDateTime`(date-time), `deliveryState`(`SUCCEEDED` / `FAILED` / `PENDING`), `errorMessage`(string。HTTP 応答が無かったときのエラー), `redelivery`(boolean), `sentDateTime`(date-time), `request`{`url`}, `response`{`httpStatusCode`(integer), `body`(string。2xx 以外のときのみ)}。`relationships.event` が送った `WebhookEvent` を指す。クエリ: ✅ `filter[createdDateTimeAtOrAfter]` と `filter[createdDateTimeAtBefore]` は**両方必須**（DocC では任意だが、実機は片方でも欠けると 400 `PARAMETER_ERROR.REQUIRED`、未来の日時は 409 `ENTITY_ERROR.ATTRIBUTE.INVALID`。2026-11-06）/ `filter[deliveryState]`（複数値はカンマ区切り）/ `fields[webhookDeliveries]` / `fields[webhookEvents]` / `include=event` / `limit`(≤1000) / `cursor`。SDK は `webhooks.Delivery` / `Deliveries`。

### WebhookEvent.Attributes（API 2.8）
> 📄 `eventType`(WebhookEventType), `payload`(string＝送った通知本文の JSON 文字列), `isPingEvent`(boolean), `createdDateTime`(date-time)。配信一覧の `include=event` で `included` に入る。SDK は `webhooks.Event`。

### MdmCommandExecution.Attributes（`/v1/mdmCommandExecutions`、API 2.9）
> 📄 **API 2.9（2026-12-08）で追加**。`commandType`(MdmCommandType), `channel`(string), `devicesAccepted`(integer), `devicesRejected`(integer), `error`(string), `createdDateTime`(date-time), `statusSummary`(MdmCommandStatusSummary), `perDeviceStatus`([MdmPerDeviceStatus])。いずれも必須の印と説明が無い。実行（POST）の応答の例は `commandType` / `channel` / `devicesAccepted` / `devicesRejected`、取得（GET）の応答の例は `commandType` / `channel` / `createdDateTime` / `statusSummary` / `perDeviceStatus`。`fields[mdmCommandExecutions]` で絞れる（`commandParam` は無い）。SDK は `devices.MdmCommandExecution`（`StatusSummary` は無い場合に nil）。✅ 実機（demo, 2026-12-15）: 実行 ID は小文字の UUID。POST の応答は DocC の例どおり 4 属性だけ（`channel` は `DEVICE`）。GET の応答は `channel` が小文字の `device` で、`devicesAccepted` / `devicesRejected` / `error` は null（SDK は 0 と空文字列として読む）。全対象が拒否されると、POST の応答の実行 ID が空になる。
- `MdmCommandStatusSummary`: `total`!, `pending`!（まだ応答していない端末の数）, `acknowledged`!, `error`!（すべて integer）。SDK は `devices.MdmCommandStatusSummary`。
- `MdmPerDeviceStatus`: `serialNumber`!(string), `status`!(string。値の一覧なし。DocC の例は `Acknowledged` / `Error`。✅ demo 2026-12-15: 実際は `ACKNOWLEDGED`（すべて大文字）と、応答していない端末の `PENDING`。`ERROR` は未観測。`ERASE_DEVICE` の実行は、端末が消去されて再登録した後も `PENDING` のままだった（3 回、最長 40 分）), `respondedAtDateTime`(date-time), `errorChain`([MdmErrorChainItem]。失敗したとき)。SDK は `devices.MdmPerDeviceStatus` と定数 `MdmCommandDeviceStatusAcknowledged` / `MdmCommandDeviceStatusPending` / `MdmCommandDeviceStatusError`。✅ demo 2026-12-15: 取得の応答には、DocC に無い `rejectionReason`（null）もあった（❓ 型と意味。SDK はデコードしない）。
- `MdmErrorChainItem`: `localizedDescription`!(string), `errorCode`!(integer。例 12064), `errorDomain`!(string。例 `MCMDMErrorDomain`)。SDK は `devices.MdmErrorChainItem`。
- 作成の本文 `MdmCommandExecutionCreateRequest`: `data.type`!(`mdmCommandExecutions`), `data.attributes`!{`commandType`!, `channel`!(string), `targets`!([MdmCommandTarget]。`serialNumber`! だけ、最大 100), `commandParam`(MdmCommandParams)}。SDK は `devices.ExecuteMdmCommandInput`（シリアルの配列で受け取り、`channel` の既定は `DEVICE`）。
- `MdmCommandParams`: `message` / `phoneNumber`（`DEVICE_LOCK`・`ENABLE_LOST_MODE`。`ENABLE_LOST_MODE` はどちらか必須）、`footnote`（`ENABLE_LOST_MODE`）、`newPassword` / `currentPassword`（`SET_RECOVERY_LOCK`・`SET_FIRMWARE_PASSWORD`）、`password`（`SET_FIRMWARE_PASSWORD`）、`preserveDataPlan` / `disallowProximitySetup`（boolean、`ERASE_DEVICE`。既定値の記述なし）、`keyType`（`ROTATE_FILE_VAULT_KEY`。値の一覧なし）。すべて任意。パスワードは応答で返らない。SDK は `devices.MdmCommandParams`（真偽値は false を明示できる `*bool`）。

### 補助オブジェクト
- `UserPhoneNumber`: `phoneNumber`(string), `type`(UserPhoneNumberType)
- `UserRoleOuMapping`: `roleName`(string), `ouId`(string)

---

## 3. Objects and Data Types（67件・一覧）

### リソースオブジェクト
`OrgDevice` / `MdmDevice` / `MdmDeviceDetail` / `MdmServer` / `OrgDeviceActivity` / `AppleCareCoverage` /
`ActivationLockStatus`（API 2.5） / `User` / `UserGroup` / `OrganizationalUnit`（API 2.2） / `App` / `Package` / `Blueprint` / `Configuration` /
`Webhook` / `WebhookDelivery` / `WebhookEvent` / `WebhookPing`（API 2.8） / `MdmCommandExecution`（API 2.9）
各 `{ type!, id!, attributes, links(ResourceLinks), relationships? }`。
- API 2.9 のその他のオブジェクト: `InstalledApp`（`MdmDeviceDetail.installedApps` の要素。SDK は `devices.InstalledApp`）、コマンド実行用の `MdmCommandExecutionCreateRequest` / `MdmCommandParams` / `MdmCommandTarget` / `MdmPerDeviceStatus` / `MdmCommandStatusSummary` / `MdmErrorChainItem` / `MdmCommandExecutionResponse`（SDK は `devices` の同名の型と `ExecuteMdmCommandInput`）

### リクエストボディ
| 型 | 用途 |
|---|---|
| `OrgDeviceActivityCreateRequest` | デバイス割り当て/解除/MDM移行アクティビティ作成（移行系は `activityTypeMetadata` 付き、API 2.3+） |
| `BlueprintCreateRequest` / `BlueprintUpdateRequest` | Blueprint 作成 / 更新 |
| `Blueprint{Apps,Configurations,Packages,OrgDevices,Users,UserGroups}LinkagesRequest` | リレーション割り当て（`{data:[{type,id}]}`） |
| `ConfigurationCreateRequest` / `ConfigurationUpdateRequest` | Configuration 作成 / 更新 |
| `WebhookCreateRequest` / `WebhookUpdateRequest` / `WebhookDeliveryCreateRequest` / `WebhookPingCreateRequest` | Webhook 作成 / 更新、再配信（`relationships.template` に過去の配信）、ping（`relationships.webhook`）（API 2.8） |
| `MdmCommandExecutionCreateRequest` | デバイス管理コマンドの実行（`targets` / `commandType` / `channel` が必須、`commandParam` は任意）（API 2.9） |

### レスポンスラッパー（JSON:API 定型）
- 単体: `<Resource>Response` = `{ data(Resource!), links(DocumentLinks!) }`（MdmServer 系は `included([OrgDevice])` を含む）
- 複数: `<Resource>sResponse` = `{ data([Resource]!), links(PagedDocumentLinks!), meta(PagingInformation) }`
- リンク（リレーション）: `*LinkagesResponse` / `OrgDeviceAssignedServerLinkageResponse`
- 該当: `OrgDeviceResponse`, `OrgDevicesResponse`, `MdmDeviceResponse`, `MdmDevicesResponse`, `MdmDeviceDetailResponse`,
  `MdmServerResponse`, `MdmServersResponse`, `MdmServerDevicesLinkagesResponse`, `OrgDeviceActivityResponse`,
  `AppleCareCoverageResponse`, `ActivationLockStatusResponse`（API 2.5）, `UserResponse`, `UsersResponse`, `UserGroupResponse`, `UserGroupsResponse`,
  `UserGroupUsersLinkagesResponse`, `OrganizationalUnitResponse`, `OrganizationalUnitsResponse`, `OrganizationalUnitUsersLinkagesResponse`（API 2.2）,
  `AppResponse`, `AppsResponse`, `PackageResponse`, `PackagesResponse`,
  `BlueprintResponse`, `BlueprintsResponse`, `Blueprint*LinkagesResponse`, `ConfigurationResponse`, `ConfigurationsResponse`

### 共通（リンク / ページング / エラー）
- `ResourceLinks`: `self`(uri)
- `DocumentLinks`: `self`(uri!)
- `PagedDocumentLinks`: `first`, `next`, `self`(uri!) — `next` がカーソルページングの次URL
- `RelationshipLinks`: `include`, `related`, `self`(uri)
- `PagingInformation`: `paging`(PagingInformation.Paging!)（`total` / `limit` / `nextCursor` 等）
- `ErrorResponse`: `errors`([ErrorResponse.Errors])、`ErrorLinks`, `JsonPointer`(`pointer`!), `Parameter`(`parameter`!)

---

## 4. Audit Events（`/v1/auditEvents`）

> **クエリ（必須）**: `filter[startTimestamp]` と `filter[endTimestamp]` の**両方が必須**（✅ どちらかが無いと 400 `PARAMETER_ERROR.REQUIRED`。`filter[endTimestamp]` の必須は 2026-11-06 確認。未来の日時も受け付ける）。いずれも ISO8601(RFC3339, UTC)。SDK は `auditevents.ListRange(start, end, q)` で付与（`end` がゼロ値なら現在時刻）。
> 📄 その他のクエリ（DocC）: `filter[actorId]` / `filter[subjectId]` / `filter[type]`（いずれも **1 値のみ**。`filter[type]` は `AuditEventType` の値）、`fields[auditEvents]`（共通項目名と `eventData<Event>` キー名）、`limit`（≤1000）、`cursor`。

「Dictionaries」69件はすべて監査イベント機構（基底 `AuditEvent` + 各 `AuditEvent<Event>Attributes` ラッパー + 各 `AuditEvent<Event>` ペイロード）。

### 4.1 構造
```
AuditEvent = { type, id, attributes }
attributes = AuditEventCommonAttributes（共通）+ eventData<Event>（イベント固有、キー名は eventDataPropertyKey）
```

**AuditEventCommonAttributes（共通エンベロープ）**:
`eventDateTime`(date-time), `type`(AuditEventType!), `category`(AuditEventCategory), `actorType`(AuditEventActorType),
`actorId`(string), `actorName`(string), `subjectType`(AuditEventSubjectType), `subjectId`(string), `subjectName`(string),
`outcome`(AuditEventOutcome), `groupId`(string), `eventDataPropertyKey`(string)

> `eventDataPropertyKey` が、その時の `attributes` 内に入るイベント固有データのキー名を示す（例 `eventDataDeviceAssignedToServer`）。

### 4.2 AuditEventType（53種）
`DEVICE_ADDED_TO_ORG`, `DEVICE_REMOVED_FROM_ORG`, `DEVICE_ASSIGNED_TO_SERVER`, `DEVICE_UNASSIGNED_FROM_SERVER`,
`SUBJECT_HAS_ICLOUD_STORAGE_PURCHASE_ADDED`, `SUBJECT_HAS_ICLOUD_STORAGE_PURCHASE_REMOVED`,
`SUBJECT_HAS_APPLECARE_PURCHASE_ADDED`, `SUBJECT_HAS_APPLECARE_PURCHASE_REMOVED`, `DEVICE_IS_ERASED`,
`CONFIG_SETTINGS_CREATED`, `CONFIG_SETTINGS_UPDATED`, `CONFIG_SETTINGS_DELETED`,
`COLLECTION_CREATED`, `COLLECTION_UPDATED`, `COLLECTION_DELETED`,
`SUBSCRIPTION_CREATED`, `SUBSCRIPTION_UPDATED`, `SUBSCRIPTION_DELETED`,
`ACCOUNT_ROLE_LOCATION_CHANGED`, `ACCOUNT_ADDED`, `ACCOUNT_DELETED`,
`EXTERNAL_ACCOUNT_ASSOCIATED`, `EXTERNAL_ACCOUNT_DISASSOCIATED`,
`DOMAIN_ADDED`, `DOMAIN_REMOVED`, `DOMAIN_VERIFIED`,
`API_ACCOUNT_CREATED_WITH_KEY`, `API_ACCOUNT_CREATED_WITHOUT_KEY`, `API_ACCOUNT_DELETED`,
`API_ACCOUNT_KEY_REVOKED`, `API_ACCOUNT_KEY_GENERATED`, `API_ACCOUNT_ROLE_LOCATION_CHANGED`, `API_ACCOUNT_NAME_CHANGED`

**📄 API 2.6（2026-09-24）で追加された 17 種**:
`ROLE_CREATED`, `ROLE_UPDATED`, `TERMS_ACCEPTED`, `DOMAIN_FEDERATION_ENABLED`, `DOMAIN_FEDERATION_DISABLED`,
`BATCH_PASSWORD_RESET_INITIATED`, `EXTERNAL_ACCOUNT_INVITED`, `ACCOUNT_IMAGE_SET`, `ACCOUNT_IMAGE_REPLACED`, `ACCOUNT_IMAGE_REMOVED`,
`IDP_CREATED`, `IDP_UPDATED`, `IDP_DELETED`, `IDP_ACCOUNT_SYNC_ENABLED`, `IDP_ACCOUNT_SYNC_DISABLED`,
`APPLE_SERVICES_SETTINGS_UPDATED`, `ACCOUNT_PASSWORD_CHANGED`

**📄 API 2.8（2026-11-04）で追加された 3 種**: `WEBHOOK_CREATED`, `WEBHOOK_UPDATED`, `WEBHOOK_DELETED`（カテゴリ `WEBHOOK_ACTIVITY`、対象の種類 `WEBHOOK`）

### 4.3 イベント固有ペイロード（フィールドを持つもの）
| eventData 型 | フィールド |
|---|---|
| `AuditEventDeviceAddedToOrg` | `serialNumber`, `purchaseSourceType`(AuditEventPurchaseSourceType), `purchaseSourceId` |
| `AuditEventDeviceRemovedFromOrg` | `serialNumber`, `releaseEntityId`, `releaseEntityType`(AuditEventReleaseEntityType) |
| `AuditEventDeviceAssignedToServer` | `serialNumber`, `targetServerName` |
| `AuditEventDeviceUnassignedFromServer` | `serialNumber` |
| `AuditEventConfigSettingsCreated/Updated/Deleted` | `configType`, `configId`, `configVersion` |
| `AuditEventCollectionCreated/Updated/Deleted` | `name`, `description` |
| `AuditEventSubscriptionCreated/Updated/Deleted` | `planCaption` |
| `AuditEventSubjectHasICloudStoragePurchaseAdded/Removed` | `subscriptionId` |
| `AuditEventSubjectHasAppleCarePurchaseAdded/Removed` | `subscriptionId` |
| `AuditEventAccountRoleLocationChanged` | `accountRoleLocationList`([AuditEventAccountRoleLocation]) |
| `AuditEventApiAccountRoleLocationChanged` | `apiAccountRoleLocationList`([AuditEventAccountRoleLocation]) |
| `AuditEventApiAccountCreatedWithKey` / `KeyGenerated` / `KeyRevoked` | `keyId` |
| `AuditEventApiAccountNameChanged` | `newName` |
| `AuditEventAccountRoleLocation`（補助） | `roleName`, `locationUniqueIdentifier` |
| `AuditEventRoleCreated`（API 2.6+） | `privileges`([string]) |
| `AuditEventRoleUpdated`（API 2.6+） | `privilegesAdded`([string]), `privilegesRemoved`([string]) |
| `AuditEventTermsAccepted`（API 2.6+） | `termsName` |
| `AuditEventDomainFederationEnabled`（API 2.6+） | `activityId`, `scimActivityId` |
| `AuditEventDomainFederationDisabled`（API 2.6+） | `activityId` |
| `AuditEventBatchPasswordResetInitiated`（API 2.6+） | `activityId` |
| `AuditEventAccountPasswordChanged`（API 2.6+） | `activityId` |
| `AuditEventIdpCreated`（API 2.6+） | `vendorName`(AuditEventIdpVendorName), `protocol`(AuditEventIdpProtocol) |
| `AuditEventIdpUpdated` / `AuditEventIdpDeleted`（API 2.6+） | `vendorName`(AuditEventIdpVendorName) |
| `AuditEventIdpAccountSyncEnabled` / `AuditEventIdpAccountSyncDisabled`（API 2.6+） | `vendorName`(AuditEventIdpVendorName), `activityId` |
| `AuditEventAppleServicesSettingsUpdated`（API 2.6+） | `settingsEnabled`([string]), `settingsDisabled`([string]) |
| `AuditEventWebhookCreated` / `AuditEventWebhookUpdated`（API 2.8+） | `name`, `enabled`（DocC 上は **string**）, `eventTypes`([string]), `url`。`AuditEventWebhookDeleted` はフィールドなし。SDK は `auditevents.Webhook`（共用）。✅ 実機（2026-11-06）: `enabled` は文字列（`"true"`）。`WEBHOOK_UPDATED` には変更した属性だけが入り、ほかは `null` / 空配列。`WEBHOOK_DELETED` は `{}` |

> 上記以外（`DEVICE_IS_ERASED`, `ACCOUNT_ADDED/DELETED`, `EXTERNAL_ACCOUNT_ASSOCIATED/DISASSOCIATED/INVITED`, `DOMAIN_ADDED/REMOVED/VERIFIED`, `API_ACCOUNT_CREATED_WITHOUT_KEY/DELETED`, `ACCOUNT_IMAGE_SET/REPLACED/REMOVED` 等）は eventData にフィールドを持たない（空オブジェクト）か、共通項目のみ（📄 2026-10-08 に DocC で再確認）。

> SDK 対応: 上記フィールドありペイロードはすべて `auditevents` パッケージに型付け済み（`Payload(&v)` でデコード。API 2.6 分は `RoleCreated` / `RoleUpdated` / `TermsAccepted` / `DomainFederationEnabled` / `DomainFederationDisabled` / `BatchPasswordResetInitiated` / `AccountPasswordChanged` / `IDPCreated` / `IDP` / `IDPAccountSync` / `AppleServicesSettingsUpdated`）。`AuditEventType` も全 50 種を `Type*` 定数化。`Category*` / `Subject*` / `Actor*` / `Outcome*` / `IDPVendor*` / `IDPProtocol*` の定数もある。

---

## 5. SDK（apple-business-go）でのマッピング

| API | SDK |
|---|---|
| Type Aliases（列挙） | 文字列定数で定義（例 `configurations.TypeCustomSetting`）。本書を一次情報とする。 |
| リソース属性 | 各パッケージの `Attributes` 構造体。`OrgDevice`/`User` 等の未充足フィールドは本書から補完可能。 |
| `CustomSettingsValues.configurationProfile` | DocC 表記は `byte`(Base64) だが**実機は生 .mobileconfig XML 文字列**を要求（Base64 不可、`PayloadContent` は非空必須）。`string` に生 XML を格納。 |
| デバイス管理コマンド（API 2.9） | `devices.ExecuteMdmCommand`（送信前に DocC の制約を検証し、違反は `ErrInvalidMdmCommand`）/ `GetMdmCommandExecution` / `PollMdmCommandExecution`（`pending == 0` か `error` が空でないまで待つ）。種別は `MdmCommand*` 定数。 |
| Audit Events | `auditevents.Attributes`（共通エンベロープ型付き）＋ `EventData`（生JSON）。`Payload(&v)` で個別型へ。`DeviceAssignedToServer` 等の型を同梱。 |

> 本書のフィールドは Apple 公式 DocC（`applebusinessapi`）の取得結果に基づく。値の最終確認は公式ページで。

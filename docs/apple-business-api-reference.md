# Apple Business API — 定義リファレンス (v1)

> 本ドキュメントは、設計・実装用にAPI定義を一枚にまとめたものです。

## 0. 出典と取得経路（重要な前提）

- Apple公式ドキュメント（`developer.apple.com/documentation/applebusinessapi`）は
  **JavaScriptレンダリングのSPA**で、本文（コード例・スキーマ）を機械的に取得できません。
  DocCのJSONデータ直取得も、こちら側のfetch制約で不可でした。
- そこで代替として、**このAPIを型付きで実装した公開Goリファレンス**から定義を抽出しています:
  - `micromdm/nanoaxm` (Go) … OAuth実装・資格情報フォーマット
  - `neilmartin83/terraform-provider-axm` (Go) … 全エンドポイント＋エンティティ型＋OAuth
- **信頼度**: 認証フローの主要値は上記2実装で**一致**を確認済み。ただし二次情報由来のため、
  本番投入前にApple公式の各ページで最終確認を推奨（特に下記「要確認」項目）。
- **プロヴェナンス表記**: 記述の出所を次の印で区別する。**印の無い記述は ❓推測（二次情報由来）とみなすこと**:
  - ✅ 実機確認済み（テナント・日付つき。例: demo 2026-09-15。`livetest` で再現可能）
  - 📄 Apple 公式 DocC 確認済み
  - ❓ 推測（JSON:API の慣習・公開 Go 実装由来。未確認）

---

## 1. 接続情報

| 項目 | 値 |
|---|---|
| ベースURL (ABM) | `https://api-business.apple.com` |
| ベースURL (ASM) | `https://api-school.apple.com` |
| バージョンprefix | `/v1` |
| レート上限 | ❓ 100 req/s（出所不明の推測）。✅ 実測は遥かに手前で発火 → 下記 |
| ページネーション | カーソル方式。`meta.paging.nextCursor` / `links.next`。既定 `limit=100` |
| レスポンス形式 | JSON:API 風（`data` / `links` / `meta`、リレーションは `relationships`） |
| 認可ヘッダ | `Authorization: Bearer <access_token>` |

> ✅ **レート制限（実測: demo, 2026-09-15）**: `GET /v1/orgDevices` を並列 10（≈11 req/s）で送ったところ、
> 約 4.5 秒・計 51 リクエストで `429 Too Many Requests` が返った。ドキュメント上の「100 req/s」より遥かに手前で
> 発火する（他の公開観測でも「数 req/s の並列で throttle」という報告がある）。
> - **`429` には `Retry-After` が付く**（**秒数形式**。実測値 `60`。HTTP-date 形式ではない）。`X-RateLimit-*` のような
>   残数ヘッダーは無く、手がかりは `Retry-After` と `X-Apple-Request-Uuid`（障害調査用）のみ。ボディは
>   `application/octet-stream`（JSON:API エラー文書ではない）。
> - 制限は **API アカウント（`client_id`）単位**。SDK では `applebusiness.IsRateLimited` で判定し、
>   `APIError.RetryAfter`（秒数・HTTP-date を解釈済み）で待つ。実測では値が入っていたが、Apple は仕様を公表して
>   いないため、`RetryAfter == 0` のときのフォールバック（自前バックオフ）は保険として残すこと。
> - トークンエンドポイント（`account.apple.com`）側の 429 が `Retry-After` を付けるかは ❓未確認。

---

## 2. 認証（OAuth 2.0 / client_credentials + JWT client assertion）

### 2.1 資格情報（ABM/ASMポータルで発行）

| 項目 | 説明 | 例 |
|---|---|---|
| `client_id` | API口座のClient ID | `BUSINESSAPI.f6cb33e8-51b3-4d8c-a041-5952c4e18851` |
| `key_id` | 鍵ID | `b2100d09-ccd1-45db-9f7b-ee362dc6be6a` |
| `private_key` | ポータルからDLする秘密鍵（`.pem`、EC P-256 / ES256用） | — |
| `team_id` | issuer。**AxMでは `client_id` と同一に設定するのが通例** | — |

> 発行できるのは Organization Administrator のみ。API口座は最大50個。
> 専用カスタムロールは「Device API Manager」。

### 2.2 Step 1 — client assertion (JWT) を生成

- 署名アルゴリズム: **ES256**
- ヘッダ: `{ "alg": "ES256", "kid": "<key_id>" }`
- クレーム:

| claim | 値 |
|---|---|
| `iss` | `team_id`（AxMでは `client_id` と同一に設定する実装が一般的） |
| `sub` | `client_id` |
| `aud` | `https://account.apple.com/auth/oauth2/v2/token` |
| `iat` | 現在時刻(UNIX秒) |
| `exp` | `iat` + 最大 **180日** |
| `jti` | UUID v4（リプレイ防止の一意値） |

### 2.3 Step 2 — トークン交換

```
POST https://account.apple.com/auth/oauth2/token
Content-Type: application/x-www-form-urlencoded

grant_type=client_credentials
client_id=<client_id>
client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer
client_assertion=<上で生成したJWT>
scope=<business.api | school.api>
```

| 項目 | 値 |
|---|---|
| `scope` | `business.api`（ABM）/ `school.api`（ASM）。`client_id` が `BUSINESSAPI.` 始まりなら business |
| レスポンス | `access_token`, `token_type=Bearer`, `expires_in=3600`（=1時間） |

### 2.4 注意・要確認（2実装の差異）

- **`aud` クレーム**: 両実装とも `.../auth/oauth2/v2/token` で一致（`v2` 入り）。
- **POST先**: 実装差あり。`nanoaxm` は `.../auth/oauth2/v2/token`、`terraform-provider-axm` は
  `.../auth/oauth2/token`（`v2` なし）。→ **`v2/token` を第一候補**とし、公式OAuthページで最終確認。
- **`iss`**: `nanoaxm` は `iss=sub=client_id`、`terraform-provider-axm` は `iss=team_id`（別フィールド）。
  AxMでは `team_id == client_id` が通例のため、まずは両方 `client_id` で可。
- assertionは最大180日キャッシュ可。`access_token` は1時間ごとに再取得。

---

## 3. エンドポイント一覧（v1）

> すべて `Authorization: Bearer` 必須。パスは ベースURL + 下記。

### 3.1 ユーザー / グループ
| メソッド | パス | 用途 |
|---|---|---|
| GET | `/v1/users` | ユーザー一覧 |
| GET | `/v1/users/{id}` | ユーザー詳細 |
| GET | `/v1/userGroups` | ユーザーグループ一覧 |
| GET | `/v1/userGroups/{id}` | ユーザーグループ詳細 |
| GET | `/v1/userGroups/{id}/relationships/users` | グループ所属ユーザーID |
| GET | `/v1/organizationalUnits` | 組織単位一覧（**API 2.2+**） |
| GET | `/v1/organizationalUnits/{id}` | 組織単位詳細（**API 2.2+**） |
| GET | `/v1/organizationalUnits/{id}/relationships/users` | 組織単位所属ユーザーID（**API 2.2+**） |

### 3.2 デバイス
| メソッド | パス | 用途 |
|---|---|---|
| GET | `/v1/orgDevices` | デバイス一覧。📄 **API 2.7+**（ASM API は 1.8+、2026-10-29 追加）で絞り込みクエリ: `filter[serialNumber]` / `filter[orderNumber]` / `filter[productFamily]` / `filter[purchaseSourceType]` / `filter[status]`（いずれも複数値はカンマ区切り）と `filter[addedToOrgDateTime]` / `filter[orderDateTime]`（値の指定に加え `[GT]` / `[GTE]` / `[LT]` / `[LTE]` の範囲指定）。他に `fields[orgDevices]` / `limit`（≤1000）/ `cursor`。SDK は `ListFiltered` / `DeviceFilter`。✅ 実テナント（2026-11-06、`livetest`）: `filter[status]` / `filter[serialNumber]`（カンマ区切り 2 値を含む）/ `filter[productFamily]` / `filter[addedToOrgDateTime][GTE]` が効くことを確認（それ以外のキーと演算子は 📄 のみ） |
| GET | `/v1/orgDevices/{id}` | デバイス詳細 |
| GET | `/v1/orgDevices/{id}/relationships/assignedServer` | 割り当て先MDM（リレーション/IDのみ） |
| GET | `/v1/orgDevices/{id}/assignedServer` | 割り当て先MDM（詳細情報） |
| GET | `/v1/orgDevices/{id}/appleCareCoverage` | AppleCare保証情報。✅ 実機（2026-10-20、1 件ずつの 2 台で確認）: 応答は `data` が**配列**の一覧型（`links.self` と `meta.paging.limit` 100 付き）。要素の `type` は `appleCareCoverage`、`id` は契約番号（`agreementNumber`）か、それが無ければシリアル番号。❓ 保証が無い端末は `[]`、複数の契約が付く端末は複数要素とみられる（配列の形からの推測。実機では未確認）。SDK は `AppleCareCoverages`（全件）/ `AppleCareCoverage`（1 件目、0 件なら nil） |
| GET | `/v1/orgDevices/{id}/activationLockStatus` | ✅ Activation Lock ステータス（**API 2.5+**（ASM API は 1.7+）、2026-09-15 追加。`isLocked` / `lockType`＝`MDM`\|`USER`\|`NONE`。ID＝シリアル番号。✅ demo 2026-10-14: 管理下デバイスで `isLocked=false` / `lockType=NONE`、未管理シリアルは 404） |

### 3.3 MDMサーバ（デバイス管理サービス）
| メソッド | パス | 用途 |
|---|---|---|
| GET | `/v1/mdmServers` | MDMサーバ一覧 |
| GET | `/v1/mdmServers/{id}` | MDMサーバ単体取得（**API 2.1+**。2.0 までは 403） |
| POST | `/v1/mdmServers` | MDMサーバ作成（**API 2.1+**、201。`serverName`+`serverCertificate` 必須）。**書き込み系** |
| PATCH | `/v1/mdmServers/{id}` | MDMサーバ部分更新（**API 2.1+**、200）。**書き込み系** |
| DELETE | `/v1/mdmServers/{id}` | MDMサーバ削除（**API 2.1+**、204。割り当てデバイスが残ると不可）。**書き込み系** |
| GET | `/v1/mdmServers/{id}/relationships/devices` | サーバ配下のデバイス（シリアル/ID） |

### 3.3.1 Apple MDM 登録デバイス（組み込みデバイス管理サービス）
| メソッド | パス | 用途 |
|---|---|---|
| GET | `/v1/mdmDevices` | Apple の組み込みデバイス管理サービスに登録されたデバイスの一覧（API 2.0+。✅ ID はシリアル番号、demo 2026-12-09）。📄 **API 2.9+**（2026-12-08 追加）で `model` / `deviceCapacity` / `installedAppCount`（`fields[mdmDevices]` で指定したときだけ）と、シリアル・名前・製品ファミリ・モデル・プラットフォーム・OS バージョン・容量・登録種別・監視状態・インストール済みアプリなどの `filter[...]`（一覧は [datatypes.md](./apple-business-api-datatypes.md) の「mdmDevices の絞り込み」）。SDK は `ListMdmDevices` / `ListMdmDevicesFiltered`（`MdmDeviceFilter`）。✅ demo 2026-12-09: `filter[serialNumber]` / `filter[productFamily]` / `filter[platform]` / `filter[enrollmentType]` / `filter[deviceCapacity]` / `filter[lastCheckIn][GTE]`（10 年後で 0 台）は期待どおり。⚠️ `filter[isSupervised]` / `filter[osVersion]` / `filter[lastCheckIn]` / `filter[deviceCapacityInBytes]` など端末が報告する値は、最近チェックインした端末（9 台中 3 台）にしか一致せず、`filter[model]` はモデル識別子（カンマを含む）で 0 台（❓ 原因不明） |
| GET | `/v1/mdmDevices/{id}/details` | 登録デバイスの詳細（API 2.0+）。📄 **API 2.9+** で `udid` / `buildVersion` / `isSupervised` 等 12 属性を追加し、`storageFreeCapacity` / `storageTotalCapacity`（GB）を非推奨化。`installedApps`（最大 100 件）は `fields[mdmDeviceDetails]` で指定したときだけ。SDK は `MdmDeviceDetails` / `MdmDeviceDetailsWithInstalledApps`（全 30 属性を指定）。✅ demo 2026-12-09: 全属性を指定した応答は既定の応答と同じ属性を返す。`platform` はモデル識別子（`iPhone13,2`） |

### 3.4 アクティビティ（割り当て/解除/MDM移行）
| メソッド | パス | 用途 |
|---|---|---|
| POST | `/v1/orgDeviceActivities` | 割り当て/解除/MDM移行アクティビティ作成（バッチ）。**書き込み系** |
| GET | `/v1/orgDeviceActivities/{id}` | アクティビティの実行ステータス確認 |

`activityType`（**API 2.3+** で移行系 3 種追加、2026-08-12）:

| activityType | 用途 | `mdmServer` rel | `activityTypeMetadata` |
|---|---|---|---|
| `ASSIGN_DEVICES` | MDM サーバへ割り当て | 必須 | 不要 |
| `UNASSIGN_DEVICES` | 割り当て解除 | 必須 | 不要 |
| `ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE` | 割り当て + 期限付き移行スケジュール（**API 2.3+**） | 必須 | `mdmMigrationDeadlineDateTime` 必須（最大 90 日先。範囲外は 409） |
| `UPDATE_MDM_MIGRATION_DEADLINE` | 進行中の移行の期限変更（**API 2.3+**） | 不要 | `mdmMigrationDeadlineDateTime` 必須 |
| `CANCEL_MDM_MIGRATION` | 進行中の移行キャンセル（**API 2.3+**） | 不要 | 不要 |

移行の進捗はデバイス側属性（`isMdmMigrationCapable` / `mdmMigrationStatus` / `mdmMigrationDeadlineDateTime`、**API 2.3+**）で確認。

### 3.5 アプリ / パッケージ / ブループリント / 構成 / 監査
| メソッド | パス | 用途 |
|---|---|---|
| GET | `/v1/apps` | アプリ一覧 |
| GET | `/v1/apps/{id}` | アプリ詳細 |
| GET | `/v1/packages` | パッケージ一覧 |
| GET | `/v1/packages/{id}` | パッケージ詳細 |
| GET | `/v1/blueprints` | ブループリント一覧 |
| GET | `/v1/blueprints/{id}` | ブループリント詳細 |
| GET | `/v1/blueprints/{id}/relationships/apps` | ブループリント関連アプリ |
| GET | `/v1/configurations` | 構成一覧 |
| GET | `/v1/configurations/{id}` | 構成詳細 |
| GET | `/v1/auditEvents` | 監査イベント（範囲・絞り込みクエリあり） |

📄 `auditEvents` のクエリ（DocC で確定）: `filter[startTimestamp]` / `filter[endTimestamp]`（✅ 両方必須。どちらかが無いと 400。`filter[endTimestamp]` は 2026-11-06 確認。ISO8601）, `filter[actorId]`, `filter[subjectId]`, `filter[type]`（いずれも 1 値のみ。`type` は `AuditEventType` の 53 値。✅ API 2.6 追加値 `ROLE_UPDATED` を渡して 200 を確認、demo 2026-10-14）, `fields[auditEvents]`, `limit`（≤1000）, `cursor`。
> 旧記載の snake_case 名（`start_timestamp` / `actor_id` / `event_type` 等）は ❓二次情報由来の誤りだったため訂正。

### 3.6 Webhooks（📄 API 2.8、2026-11-04 追加）
| メソッド | パス | 用途 |
|---|---|---|
| GET | `/v1/webhooks` | Webhook 一覧（`fields[webhooks]` / `limit`≤1000 / `cursor`） |
| GET | `/v1/webhooks/{id}` | Webhook 詳細 |
| POST | `/v1/webhooks` | 作成（201）。`name` / `enabled` / `eventTypes` / `secret` / `url` はすべて必須。`secret` は応答に含まれない |
| PATCH | `/v1/webhooks/{id}` | 更新（200）。属性はすべて任意 |
| DELETE | `/v1/webhooks/{id}` | 削除（204） |
| GET | `/v1/webhooks/{id}/deliveries` | 配信一覧。✅ **`filter[createdDateTimeAtOrAfter]` と `filter[createdDateTimeAtBefore]` は両方必須**（DocC では任意だが、片方でも欠けると 400 `PARAMETER_ERROR.REQUIRED`。未来の日時は 409 `ENTITY_ERROR.ATTRIBUTE.INVALID`「Filter cannot be in the future」。2026-11-06 実機確認）。ほかに `filter[deliveryState]` / `include=event`（`included` に `webhookEvents`） |
| POST | `/v1/webhookDeliveries` | 再配信（201）。`relationships.template.data` = `{type: webhookDeliveries, id}` |
| POST | `/v1/webhookPings` | ping（201）。`relationships.webhook.data` = `{type: webhooks, id}`。Apple が `webhookPingCreated` を送る |

📄 受信: Apple は登録した URL に HTTPS POST で通知する。本文は `{data:{type, id, version, attributes, relationships}}` で、`type` は `orgDeviceAttributeChanged` のような camelCase（購読時の `eventTypes` とは表記が異なる）。署名はヘッダ `x-apple-signature: hmacsha256=<hex>`（本文を `secret` で HMAC-SHA256 した 16 進）。再送の方針やタイムスタンプは公式に記載がなく、再配信は `webhookDeliveries` で依頼する。SDK は `webhooks` パッケージ。管理 API に加えて、受信の補助として `VerifySignature` / `VerifyRequest`（署名検証。公式記事のテストベクタで検証済み）と `ParseNotification`（本文の解析。通知の種類の定数 `Notification*` と購読用の `EventType*` の対応、各イベントの属性型）を提供する（#60）。受信サーバ本体はアプリ側の責務。✅ 実機（2026-11-06）: 配信一覧の ping イベントの `payload` は `{"data":{"type":"webhookPingCreated","version":1,"attributes":{"createdDateTime":…}}}` で、`ParseNotification` で解析できた。公式記事の例と違い **`id` が無い**ため、重複除去に `id` を使う場合は空の可能性を考慮する（デバイスのイベントの `id` は実機未確認）。

✅ 実テナント（2026-11-06、`livetest` の `TestWebhook_Lifecycle`）: 作成 → 取得 → 更新 → ping → 配信一覧（`include=event`）→ 再配信 → 削除（削除後の取得は 404）。名前解決できない URL への ping の配信は `FAILED` で、`errorMessage` に Apple の送信プロキシのエラーが入り、`response` は無い。ping の ID は、配信が指すイベントの ID と同じだった。再配信は `PENDING`・`redelivery=true` の新しい配信として返る。監査イベントは `WEBHOOK_CREATED` / `WEBHOOK_UPDATED` / `WEBHOOK_DELETED`（カテゴリ `WEBHOOK_ACTIVITY`、`subjectType=WEBHOOK`、`subjectId`＝Webhook の ID）が記録された。

### 3.7 デバイス管理コマンド（📄 API 2.9、2026-12-08 追加）
| メソッド | パス | 用途 |
|---|---|---|
| POST | `/v1/mdmCommandExecutions` | Apple の組み込みデバイス管理サービスに登録された端末へ、コマンドを実行する（201）。**書き込み系で、実際の端末に作用する**。本文は `MdmCommandExecutionCreateRequest`。`targets`（`{serialNumber}` の配列、最大 100）・`commandType`・`channel` が必須、`commandParam` は任意。応答は実行 ID と `devicesAccepted` / `devicesRejected`。エラーは 400 / 401 / 403 / 409 / 422 / 429 |
| GET | `/v1/mdmCommandExecutions/{id}` | 実行の状態（200）。DocC は「送った実行の状態をポーリングする」用途と書く。`statusSummary`（`total` / `pending` / `acknowledged` / `error`）と端末ごとの `perDeviceStatus`。エラーは 400 / 401 / 403 / 404 / 429。`fields[mdmCommandExecutions]` に `commandParam` は無い（パスワードは返らない） |

📄 `commandType`（`MdmCommandType`）と対象・前提:

| `commandType` | `commandParam` | 対象・前提（DocC） |
|---|---|---|
| `DEVICE_LOCK` | `message` / `phoneNumber` | Mac または Apple Vision Pro をロック。BYOD 不可、ロック保留中・ロック済みは不可 |
| `ERASE_DEVICE` | `preserveDataPlan` / `disallowProximitySetup` | 全コンテンツと設定を消去（**取り消せない**）。BYOD 不可、消去保留中は不可。2 つの真偽値の既定値は記述なし |
| `CLEAR_PASSCODE` | なし | 監視下の iPhone / iPad のパスコードを外す。パスコードとエスクロー済みのアンロックトークンが必要。紛失モード中は不可。BYOD 不可 |
| `SET_RECOVERY_LOCK` | `newPassword` / `currentPassword` | Apple シリコンの Mac のリカバリロックのパスワードを設定・変更 |
| `ROTATE_FILE_VAULT_KEY` | `keyType` | Mac の FileVault 復旧キーをローテーション（`keyType` の値は記述なし） |
| `SET_FIRMWARE_PASSWORD` | `newPassword` / `currentPassword` / `password` | Intel の Mac のファームウェアパスワードを設定・変更 |
| `ENABLE_LOST_MODE` | `message` / `phoneNumber`（どちらか必須）/ `footnote` | 監視下の iPhone / iPad を紛失モードにする。BYOD 不可 |
| `DISABLE_LOST_MODE` | なし | iPhone / iPad の紛失モードを解除。BYOD 不可 |
| `PLAY_LOST_MODE_SOUND` | なし | 紛失モード中の iPhone / iPad で音を鳴らす。BYOD 不可 |

📄 紛失モード中の端末は、解除されるまで他のコマンドをエラー 12078 で拒否する。

**待機の終了条件**: 実行リソースには、アクティビティの `status` に当たる「実行全体の状態」が無い。📄 `pending` は「まだ応答していない端末の数」なので、SDK の `PollMdmCommandExecution` は `statusSummary.pending == 0` で終える。`statusSummary` が無い応答では待ち続ける。❓ 実行全体の `error`（DocC に説明なし）が空でなければ、そこで終える。端末はチェックインするまで応答しないため、呼び出し側は ctx に期限を付ける。

✅ 実機（demo, 2026-12-15, `livetest` の 1〜3 段目。監視下の iPhone 1 台）:

- 存在しない実行 ID の取得は 404（`IsNotFound`）。
- 組織に無いシリアル宛ての `PLAY_LOST_MODE_SOUND` は、エラーではなく成功の応答（2xx）で、`devicesAccepted` = 0・`devicesRejected` = 1、**実行 ID は空**だった。実行が作られないので、状態は取得できない。
- 紛失モードの `ENABLE_LOST_MODE` → `PLAY_LOST_MODE_SOUND` → `DISABLE_LOST_MODE` は、3 つとも `devicesAccepted` = 1 で受け付けられ、端末は送信から約 2 秒で応答した（`statusSummary` は `total=1 pending=0 acknowledged=1 error=0`）。解除の直後、端末の詳細の `lostModeStatus` は `DISABLED` に戻っていた。紛失モード中の `PLAY_LOST_MODE_SOUND` は 12078 にならない。
- 実行 ID は小文字の UUID（例: `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`）。
- 実行（POST）の応答: `commandType` / `channel`（`DEVICE`）/ `devicesAccepted` / `devicesRejected` だけで、`createdDateTime` と `statusSummary` は無い。
- 取得（GET）の応答: `channel` は **小文字の `device`**、`devicesAccepted` / `devicesRejected` は null（SDK は 0 と読む。下の 4 段目で生の応答を確認）。`createdDateTime` は小数秒の桁数が一定でない（例: `…T09:43:01.63Z`）。
- `perDeviceStatus[].status` は **`ACKNOWLEDGED`（すべて大文字）**。DocC の例の `Acknowledged` と大文字小文字が異なる。SDK の定数 `MdmCommandDeviceStatusAcknowledged` は実際の値に合わせた（#72）。`ERROR` は未観測（❓ DocC の例は `Error`）。比較は大文字小文字を区別しない方法（`strings.EqualFold`）を勧める。

✅ 実機（demo, 2026-12-15, `livetest` の 4 段目。使い捨ての iPhone 1 台、送るたびにユーザーの許可を取って 1 回ずつ）:

- `CLEAR_PASSCODE`: `devicesAccepted` = 1 で受け付けられ、端末は約 7 秒で `ACKNOWLEDGED` を返した（`errorChain` なし）。端末の画面でパスコードが外れたことを確認した。この端末では、組み込みのデバイス管理サービスがアンロックトークンを預かっていたとみられる（❓ 預かりの有無を API で確かめる手段は無い）。送信の前後で、端末の詳細の値（`deviceLockStatus` は `UNLOCKED`）は変わらなかった。パスコードの有無を示す属性は無い。
- `ERASE_DEVICE`（`preserveDataPlan` / `disallowProximitySetup` は true）: `devicesAccepted` = 1 で受け付けられ、端末は消去された。初期設定の後、端末は再び管理下に入った（画面で確認）。ところが**実行の状態は、再登録の後も `pending=1` のまま**で、端末ごとの `status` は `PENDING`、`respondedAtDateTime` は null だった。そのため `PollMdmCommandExecution` は ctx の期限まで終わらない。消去の確認は、実行の状態ではなく端末の状態で行う。
- 消去の後（#76 で 2 回目、#80 で 3 回目の消去も記録。詳細は [impl-notes](./specs/68-api-2-9-mdm-commands/impl-notes.md) の 8.3・8.4）:
  - `/v1/mdmDevices/{id}/details` は、受け付けから 1 秒以内に 404 になった。端末が再登録すると、詳細は再び読め、`lastEnrollment` は再登録の時刻（送信前より新しい）になった。再登録までは、端末で初期設定を進めて約 4 分・約 8 分半・約 8 分。
  - 1 回目の消去の後、端末は Apple Business の画面で「承認待ち」になり、管理者が承認するまで詳細は 404 のままだった（承認から 30 秒以内に戻った）。2 回目と 3 回目は承認待ちにならなかった（理由は ❓）。
  - 📄 Apple Business のユーザガイド「[組み込みのデバイス管理の登録方法](https://support.apple.com/ja-jp/guide/business/axma9a72e8a5/web)」（自動デバイス登録の節）: デバイスサブスクリプションのあるデバイスは、管理を始める前に手動の承認が要る。ブループリントの確認時に自動の承認を選べるが、対象は新しく追加され、かつ過去に Apple Business で承認・管理されたことのないデバイスだけ。消去して再登録した端末については書かれていない。
  - ✅ demo テナントには AppleCare+ for Business のプランが無い（2026-12-15、ユーザーが Apple Business の画面で確認）。それでも 1 回目の消去の後は承認待ちになったので、ガイドの条件だけでは説明できない。ガイドは「デバイスサブスクリプション」を定義していない（❓ 何を指すか。AppleCare+ のデバイスプランのことかは分からない）。
  - 📄 API には承認待ちを示す属性が無い（DocC の詳細の `isUserApprovedMdm` は、ユーザーが承認した MDM 登録かを示す別の属性）。承認待ちは、詳細の 404 としてしか見えない。
  - `deviceEraseStatus` は消去の前後とも `NOT_ERASED` で、`ERASED` は見えなかった（消去の途中は詳細が 404）。実行の状態は 3 回とも `PENDING` のまま（最長 40 分）。**消去が終わったことは API では判定できない**。分かるのは、受け付けられた（詳細が 404）ことと、再登録した（`lastEnrollment` が新しい）こと。
  - `/v1/mdmDevices`（シリアルで絞り込み）は、1 回目の後は再登録（承認待ち）の後も 1 件、2 回目と 3 回目は送信から約 31 秒で 0 件だった（3 回目は、再登録の後に 1 件に戻った）。アクティベーションロックは消去の前後とも `NONE`。
- 取得（GET）の応答の `devicesAccepted` / `devicesRejected` / `error` は null だった（SDK は 0 と空文字列として読む）。`perDeviceStatus[]` に、DocC に無い `rejectionReason`（null）があった（❓ 型と意味。SDK はデコードしない）。

**再送**: SDK は実行の POST を 429 でだけ再送する（コアの方針）。5xx・ネットワークエラーでは、受け付けられた可能性があるので再送しない。実行の一覧 API は無いので、応答を受け取れなかった実行は ID で追えない。送り直す前に、`/v1/mdmDevices/{id}/details` で端末の状態を確かめる。

❓ DocC で確定しなかった点（SDK の扱いは [設計](./specs/68-api-2-9-mdm-commands/design.md) の「DocC で確定しなかった点の扱い」）:

1. `channel` の値の一覧（DocC の例は `DEVICE` だけ。SDK は未指定なら `DEVICE` を送る。✅ demo 2026-12-15: POST の応答は `DEVICE`、GET の応答は `device`）
2. 実行全体の `error` の意味
3. 拒否された端末・オフラインの端末が `total` / `pending` に数えられるか（数えられると `pending` は 0 にならない。✅ demo 2026-12-15: 全対象が拒否されると実行そのものが作られない。受け付けと拒否が混ざったときとオフラインの端末は ❓）
4. `perDeviceStatus[].status` の値の一覧（DocC の例は `Acknowledged` / `Error` だけ。✅ demo 2026-12-15: 実際は `ACKNOWLEDGED` と、応答していない端末の `PENDING`。応答前の端末も `perDeviceStatus` に現れる。`ERROR` などほかの値は ❓）
5. `keyType` の値、`SET_FIRMWARE_PASSWORD` での `password` と `newPassword` の使い分け
6. `DEVICE_LOCK`（Mac）の解除用 PIN の扱い（`commandParam` に PIN が無い）
7. 全対象が拒否されたときの応答（201 で `devicesAccepted` = 0 か、409 / 422 か。✅ demo 2026-12-15: 組織に無いシリアル 1 件では、成功の応答で `devicesAccepted` = 0・`devicesRejected` = 1、実行 ID は空。ほかの理由で拒否されたときは ❓）
8. エラー 12078 が現れる場所（実行の応答か、端末ごとの `errorChain` か）
9. 組み込みのデバイス管理サービスが、`CLEAR_PASSCODE` に必要なアンロックトークンを預かっているか（✅ demo 2026-12-15: iPhone 1 台で `CLEAR_PASSCODE` が成功した。ほかの端末・登録の経路でも預かっているかは ❓）
10. `preserveDataPlan` / `disallowProximitySetup` を省略したときの既定値と、消去後に端末が `mdmDevices` に残るか（既定値は ❓ のまま。✅ demo 2026-12-15: 詳細は受け付けから再登録まで 404 で、承認待ちのときは承認まで 404。一覧は 0 件になったときと残ったときがあった）
11. 端末で変えた端末名が `deviceName` に反映されるか（✅ demo: 2026-12-12 は変更後のチェックインから約 18 分の時点で、詳細にも一覧にも出ていなかった。2026-12-15 には詳細の `deviceName` に出ていた。一覧の `deviceName` は機種名のまま。反映までの時間は ❓）
12. 組織のアクティベーションロック（種別 `MDM`）が掛かった端末を消去したとき、設定アシスタントで止まらずに進めるか（未観測: 消去した端末のロックは `NONE` だった）
13. 紛失モードでない端末へ `DISABLE_LOST_MODE` を送ったときの応答と挙動

SDK は `devices.ExecuteMdmCommand` / `GetMdmCommandExecution` / `PollMdmCommandExecution`（#68）。実機での確認は、iPhone 向けの 5 種（紛失モードの 3 種・`CLEAR_PASSCODE`・`ERASE_DEVICE`。✅ demo 2026-12-15）。Mac 向けの 4 種は未実施（`livetest` の手順は [livetest/README.md](../livetest/README.md) の「デバイス管理コマンド」）。

---

## 4. 主要エンティティのフィールド定義

### 4.1 User（`/v1/users`）
| フィールド | 型 | 説明 |
|---|---|---|
| `id` | String | ユーザーID |
| `managed_apple_account` | String | Managed Apple Account |
| `email` | String | メールアドレス |
| `first_name` / `middle_name` / `last_name` | String | 氏名 |
| `job_title` | String | 役職 |
| `department` / `division` / `cost_center` | String | 部門 / 部署 / コストセンター |
| `employee_number` | String | 従業員番号 |
| `phone_numbers` | List<{`phone_number`,`type`}> | 電話番号 |
| `is_external_user` | Boolean | 外部ユーザーか |
| `status` | String | ステータス |
| `role_ou_list` | List<{`ou_id`,`role_name`}> | ロールと組織単位の対応 |
| `start_date_time` / `created_date_time` / `updated_date_time` | String | 各日時 |
| `type` | String | リソース種別 |

### 4.2 User Group（`/v1/userGroups`）
| フィールド | 型 | 説明 |
|---|---|---|
| `id` | String | グループID |
| `name` | String | グループ名 |
| `group_type` | String | グループ種別 |
| `ou_id` | String | 組織単位ID |
| `status` | String | ステータス |
| `total_member_count` | Number | メンバー数 |
| `user_ids` | List<String> | 所属ユーザーID |
| `created_date_time` / `updated_date_time` | String | 各日時 |
| `type` | String | リソース種別 |

### 4.2.1 Organizational Unit（`/v1/organizationalUnits`、API 2.2）
| フィールド | 型 | 説明 |
|---|---|---|
| `id` | String | 組織単位ID |
| `name` | String | 組織単位名 |
| `description` | String | 説明 |
| `created_date_time` / `updated_date_time` | String | 各日時 |
| `type` | String | `organizationalUnits` |

所属ユーザーは `GET /v1/organizationalUnits/{id}/relationships/users`（linkage＝`{type:users,id}`）で取得。

### 4.3 Org Device（`/v1/orgDevices`）
| フィールド | 型 | 説明 |
|---|---|---|
| `id` | String | 不透明なリソースID |
| `serial_number` | String | シリアル番号 |
| `device_model` | String | モデル名 |
| `product_family` | String | iPhone / iPad / Mac / AppleTV / Watch / Vision |
| `product_type` | String | 例: iPhone14,3 / iPad13,4 / MacBookPro14,2 |
| `color` / `device_capacity` | String | 色 / 容量 |
| `part_number` / `order_number` | String | 部品番号 / 注文番号 |
| `order_date_time` / `added_to_org_date_time` / `released_from_org_date_time` | String | 注文日時 / 組織追加日時 / 解放日時(未解放はnull) |
| `status` | String | **ASSIGNED / UNASSIGNED**（ASSIGNEDなら別APIで割り当て先取得） |
| `wifi_mac_address` / `bluetooth_mac_address` | String | MACアドレス |
| `ethernet_mac_address` | List<String> | 内蔵EthernetのMAC |
| `imei` / `meid` | List<String> | IMEI / MEID（あれば） |
| `eid` | String | EID（あれば） |
| `purchase_source_id` / `purchase_source_type` | String | 購入元ID / 種別（Apple Customer / Reseller） |
| `updated_date_time` | String | 最終更新日時 |
| `type` | String | リソース種別 |

### 4.4 MDM Server（`/v1/mdmServers`）
| フィールド | 型 | 説明 |
|---|---|---|
| `id` | String | リソースID |
| `server_name` | String | サービス名 |
| `server_type` | String | **MDM / APPLE_CONFIGURATOR / APPLE_MDM**（読み取り専用） |
| `status` | String | **ACTIVE / INACTIVE / DELETED**（API 2.1+、読み取り専用） |
| `device_count` | Integer | 割り当てデバイス数（API 2.1+、読み取り専用） |
| `enable_mdm_disown_flag` | Boolean | デバイスの disown 許可（API 2.1+） |
| `default_product_families` | [String] | 既定割り当ての製品ファミリ **APPLE_TV / IPAD / IPHONE / IPOD / MAC / VISION / WATCH**（API 2.1+、更新可） |
| `last_connected_date_time` / `last_connected_ip` | String | 最終接続日時 / 接続元IP（API 2.1+、読み取り専用） |
| `created_date_time` / `updated_date_time` | String | 各日時 |
| `type` | String | `mdmServers` |

作成/更新の証明書は `serverCertificate: { name(String!), data(String!=Base64 X.509) }`。

### 4.5 Assigned Server Info（`/v1/orgDevices/{id}/assignedServer`）
`device_id`, `server_id`, `server_name`, `server_type`(MDM/APPLE_CONFIGURATOR/APPLE_MDM),
`created_date_time`, `updated_date_time`。

### 4.5.1 Activation Lock Status（`/v1/orgDevices/{id}/activationLockStatus`、📄 API 2.5）
| フィールド | 型 | 説明 |
|---|---|---|
| `type` | String | `activationLockStatus` |
| `id` | String | デバイスのシリアル番号 |
| `isLocked` | Boolean | Activation Lock 中か |
| `lockType` | String | **MDM / USER / NONE**（`isLocked` が true のときのロック種別。MDM＝デバイス管理サービス、USER＝個人の Apple Account） |

クエリ `fields[activationLockStatus]`（`isLocked`, `lockType`）。組織が管理していないシリアルは 404。`OrgDevice.Relationships` に `activationLockStatus` が追加されている。
✅ 実機（demo, 2026-10-14, `livetest`）: 管理下の実デバイスで `isLocked=false` / `lockType="NONE"` を取得、存在しないシリアル（`LIVETEST0000`）は 404（`IsNotFound`）。`MDM` / `USER` の観測はまだ無い。📄 Apple School Manager API でも 1.7 で同じエンドポイント（`api-school.apple.com/v1/orgDevices/{id}/activationLockStatus`）が提供される。
📄 注記: デバイスが管理対象として無効な internal-only のロック状態を報告した場合、予期しないサーバーエラーで失敗することがある。SDK は `devices.ActivationLockStatus`。

### 4.6 Audit Event（`/v1/auditEvents`）
`id`, `actor_id` / `actor_name` / `actor_type`, `subject_id` / `subject_name` / `subject_type`,
`category`, `event_type`, `outcome`, `event_date_time`, `group_id`,
`event_data_json`（イベント固有ペイロード）, `type`。

---

## 5. 3ペインUIへのマッピング案

| 左ペイン（種別） | 中央（一覧API） | 右ペイン（詳細API） |
|---|---|---|
| Users | `GET /v1/users` | `GET /v1/users/{id}`（＋所属グループ） |
| User Groups | `GET /v1/userGroups` | `GET /v1/userGroups/{id}` ＋ `/relationships/users` |
| Organizational Units | `GET /v1/organizationalUnits` | `GET /v1/organizationalUnits/{id}` ＋ `/relationships/users` |
| Devices | `GET /v1/orgDevices` | `GET /v1/orgDevices/{id}` ＋ `/assignedServer` ＋ `/appleCareCoverage` |
| MDM Servers | `GET /v1/mdmServers` | `/v1/mdmServers/{id}/relationships/devices`（配下端末） |
| Activities | `GET /v1/orgDeviceActivities/{id}` | 同左（ステータス） |
| Audit Events | `GET /v1/auditEvents` | イベント詳細（行展開） |

---

## 6. 制約・注意

- **トークンはフルアクセス**（エンドポイント単位の権限分離なし）。`.pem` を持つ＝そのテナントで可能な全操作が可能。
  保管は暗号化必須、フロントには絶対に出さない。
- 旧来の制約として「デバイスのrelease」「移行期限の設定」「MDMトークンの自動更新」はAPI不可とされてきたが、
  **移行期限の設定は API 2.3（2026-08-12）で可能になった**（`ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE` 等）。
  他もAPIは拡張が続いているため、最新可否は公式で要再確認。
- 本書のフィールド・挙動は公開Go実装（MPL-2.0等）由来の**実測・推定**。確定はApple公式の各エンドポイントページで。

---

## 7. Blueprints / Configurations（組み込みデバイス管理）— 確定版

2026年4月の統合で組み込みMDMが無料化・統合され、**Configurations** と **Blueprints** が利用可能。
Configurations はセキュリティ/ネットワーク等の設定単位、Blueprints は **apps・configurations・packages を束ねて
デバイス/ユーザー/グループへ割り当てる**単位（「一度作れば全体へ展開」）。デバイスへの割り当ては Blueprint の
`orgDevices`（または `users` / `userGroups`）リレーションへの追加で行う（MDMの `orgDeviceActivities` とは別系統）。

> 以下のエンドポイント・リクエストボディ・ステータス・`type` リテラルは、フルCRUDを実装した公開Goリファレンス
> （`terraform-provider-axm`）から確定したもの。実装準拠で信頼度は高いが、最終確認は Apple 公式ページ推奨。

### 7.1 Blueprint — 読み取り

| メソッド | パス | 返却 |
|---|---|---|
| GET | `/v1/blueprints`（`limit` / `cursor`） | Blueprint 配列（カーソルページング） |
| GET | `/v1/blueprints/{id}` | Blueprint 単体 |
| GET | `/v1/blueprints/{id}/relationships/{rel}` | 関連リソースID配列（ページング）。`rel` = `apps` / `configurations` / `packages` / `orgDevices` / `users` / `userGroups` |

- 属性: `name` / `description` / `status` / `appLicenseDeficient` / `createdDateTime` / `updatedDateTime`。
- 注: 権限や状態によっては `GET .../relationships/{rel}` が 403 を返すことがある（リファレンス実装は割り当て状態を
  自前で保持して回避している）。アプリ側で割り当てを保持する設計が無難。

### 7.2 Blueprint — 操作系（書き込み・確定）

**作成** `POST /v1/blueprints` → 200 / 201

```json
{
  "data": {
    "type": "blueprints",
    "attributes": { "name": "Engineering Onboarding", "description": "..." },
    "relationships": {
      "apps":           { "data": [ { "type": "apps", "id": "361309726" } ] },
      "configurations": { "data": [ { "type": "configurations", "id": "config-123" } ] },
      "packages":       { "data": [ { "type": "packages", "id": "pkg-123" } ] },
      "orgDevices":     { "data": [ { "type": "orgDevices", "id": "ABC123" } ] },
      "users":          { "data": [ { "type": "users", "id": "100" } ] },
      "userGroups":     { "data": [ { "type": "userGroups", "id": "grp-1" } ] }
    }
  }
}
```
- `attributes.name` 必須、`description` 任意。
- ✅ **実機（demo, 2026-06 初回 / 2026-09-15 `livetest` 再確認）で `relationships` も必須**: 「中身」(`apps`/`packages`/`configurations`) と
  「割り当て先」(`orgDevices`/`users`/`userGroups`) を**各カテゴリ最低1つずつ**指定する必要がある。欠けると 409
  （中身なし=`MISSING_RESOURCES` / 割り当て先なし=`MISSING_MEMBERS`）。作成と割り当てを分離できない点に注意。`examples/write-test` / `livetest` で確認。
- ⚠️ `name` はスペース・括弧など不可（英数字・ハイフン等のみ。違反は 409 `ENTITY_ERROR.ATTRIBUTE.INVALID`）。
  Configuration の `name` はスペース・括弧可で、リソースごとに名前制約が異なる。

**更新** `PATCH /v1/blueprints/{id}` → 200。`data.type` = `blueprints`、`data.id` 必須。`attributes`（`name` / `description`）は変更分のみ。

**削除** `DELETE /v1/blueprints/{id}` → 204 No Content。

**割り当ての追加 / 削除（リレーション操作）** `{method} /v1/blueprints/{id}/relationships/{rel}` → 204 / 200

```json
{ "data": [ { "type": "orgDevices", "id": "ABC123" }, ... ] }
```
- `POST` = 追加、`DELETE` = 削除。**`PATCH`（集合の置換）は実機では拒否される（下記）。**
- `{rel}` と各要素の `type` は対応（`orgDevices` / `users` / `userGroups` / `apps` / `configurations` / `packages`）。
- 運用: 現在の集合と目標の集合を差分し、追加分を `POST`・削除分を `DELETE`。
- ✅ **実機（demo, 2026-09-15）: Blueprint 関連への `REPLACE`（PATCH）は許可されない。** `apps` / `configurations` /
  `packages` / `orgDevices` の 4 種で 403 `FORBIDDEN_ERROR`「The relationship '<rel>' does not allow 'REPLACE'. Allowed
  operations are: CREATE, DELETE, GET_RELATIONSHIP」を確認（空配列 `{"data":[]}` でも同じ）。`users` / `userGroups` は
  直接は未実行だが、同じメンバー系の `orgDevices` が 403 のため同様とみなす（❓）。このため SDK は関連操作に `AddTo`（POST）/
  `RemoveFrom`（DELETE）のみを提供し、REPLACE は提供しない（`blueprints.Replace` は v0.11.0 で削除、#44）。集合を変えるには
  現在値を差分して `AddTo` / `RemoveFrom` を適用する。403 の契約は `livetest`（`go test -tags livetest ./livetest`）が生の
  PATCH で継続検証する。詳細は [#44](https://github.com/hitoshiichikawa/apple-business-go/issues/44)。

### 7.3 Configuration — 読み取り / 操作系（確定）

属性: `type`（= 構成種別。`AIR_DROP` / `AUTHENTICATION_SCREEN_LOCK` / `CUSTOM_SETTING` 等）/ `name` /
`configuredForPlatforms[]`（`PLATFORM_IOS` / `PLATFORM_MACOS` 等）/
`customSettingsValues` { `configurationProfile`（.mobileconfig XML）, `filename` }（`CUSTOM_SETTING` のみ）/ 日時。

| メソッド | パス | ステータス |
|---|---|---|
| GET | `/v1/configurations`, `/v1/configurations/{id}` | 200 |
| POST | `/v1/configurations` | 200 / 201 |
| PATCH | `/v1/configurations/{id}` | 200 |
| DELETE | `/v1/configurations/{id}` | 204 |

**作成（`CUSTOM_SETTING` の例）** `POST /v1/configurations`

```json
{
  "data": {
    "type": "configurations",
    "attributes": {
      "type": "CUSTOM_SETTING",
      "name": "Wi-Fi Configuration",
      "configuredForPlatforms": [ "PLATFORM_IOS", "PLATFORM_MACOS" ],
      "customSettingsValues": {
        "configurationProfile": "<?xml ... .mobileconfig の中身 ...>",
        "filename": "WiFi.mobileconfig"
      }
    }
  }
}
```
- 外側 `data.type` は JSON:API リソース種別 `configurations`、`attributes.type` は構成種別（`CUSTOM_SETTING`）。
- `CUSTOM_SETTING` では `configurationProfile`（.mobileconfig の中身＝**生 XML**。Base64 化は不可）と `filename` が必須。
  `PayloadContent` は**非空**（最低1ペイロード）でないと 400。`examples/write-test` で確認。
- 更新は `data.id` 指定で変更分の `attributes` を送る（`name` はポインタ＝変更分のみ）。

### 7.4 SDK へのマッピング（実装予定）

| 操作 | SDKメソッド（案） |
|---|---|
| `blueprints.List` / `Get` / `Relationship(rel)` | 読み取り |
| `blueprints.Create` / `Update` / `Delete` | 操作系 |
| `blueprints.AddTo(rel, ids)` / `RemoveFrom(rel, ids)` | 割り当て（REPLACE は実機非対応のため未提供。#44） |
| `configurations.List` / `Get` / `Create` / `Update` / `Delete` | 構成 |

---

## 8. Apps / Packages / Audit Events（公式DocC 確認済み）

出典: `developer.apple.com/documentation/applebusinessapi`（JSレンダリングのためブラウザの DocC データで確認）。

### 8.1 App（`/v1/apps`）
`App = { type, id, attributes: App.Attributes, links }`
App.Attributes: `name`(string) / `bundleId`(string) / `version`(string) /
**`supportedOS`（`[SupportedOS]` = 文字列配列）** / `isCustomApp`(boolean) / `appStoreUrl`(string) / `websiteUrl`(string)
※ `supportedOS` は配列。SDK は `[]string`。

### 8.2 Package（`/v1/packages`）
Package.Attributes: `name` / `url` / `hash` / `bundleIds`(`[string]`) / `description` / `version` /
`createdDateTime`(date-time) / `updatedDateTime`(date-time) — SDK と一致。

### 8.3 Audit Events（`/v1/auditEvents`）
`AuditEvent = { type, id, attributes }`。`attributes` は **共通エンベロープ `AuditEventCommonAttributes`** ＋
**イベント固有ペイロード `eventData<Event>`** の組み合わせ（DocC 確認済み）。
- 共通: `eventDateTime` / `type`(AuditEventType) / `category` / `actorType`/`actorId`/`actorName` /
  `subjectType`/`subjectId`/`subjectName` / `outcome` / `groupId` / `eventDataPropertyKey`
- 固有: `eventDataPropertyKey` が示すキー（例 `eventDataDeviceAssignedToServer`）にイベント固有データ。
  例: `AuditEventDeviceAssignedToServer` = `{ serialNumber, targetServerName }`。
- `AuditEventType` は 50 種（📄 API 2.6、2026-09-24 で `ROLE_*` / `IDP_*` / `DOMAIN_FEDERATION_*` / `ACCOUNT_IMAGE_*` など 17 種追加）。各 eventData のフィールドは `docs/apple-business-api-datatypes.md` §4 に集約。
- クエリ: **`filter[startTimestamp]` と `filter[endTimestamp]` が必須**（✅ どちらかが無いと 400。2026-11-06 確認）。ISO8601。SDK は `ListRange` で付与（`end` がゼロ値なら現在時刻）。📄 他に `filter[actorId]` / `filter[subjectId]` / `filter[type]`（各 1 値）/ `fields[auditEvents]` / `limit`(≤1000) / `cursor`。
→ SDK `auditevents.Attributes` は共通項目を型付きで保持し、`EventData`(生JSON) を `Payload(&v)` で個別型へデコード。
  主要イベント型（`DeviceAssignedToServer` 等）を同梱。
（前回「純ユニオン」と記載したが、`AuditEventCommonAttributes` の存在を確認し訂正。参照実装のフラットな
`actorId`/`actorName` はこの共通エンベロープに相当し、現行公式とも整合する。）

---

## 付録: 参照した公開実装

- `github.com/micromdm/nanoaxm` — Go。OAuth・資格情報フォーマット。
- `github.com/neilmartin83/terraform-provider-axm` — Go。全エンドポイント＋型＋OAuth＋各エンドポイントのサンプル。
- 参考: `rodchristiansen/asbmutil`(Swift), `karthikeyan-mac/AppleBusinessANDSchoolManagerAPI`(Python), `EUCTechTopics/PSABM`(PowerShell)。

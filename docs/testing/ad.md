# Ad test matrix

Design-level unit matrix for the **Ad** service (Slice 1: `CreateAd`, `GetAd`, `GetAdVersion`, `ListMyAds`). It is the durable team list of scenarios and expected behaviour; executable unit tests are written with the implementation. The design is [ad.md](../domain/services/ad.md); see [README.md](README.md) for the overall testing approach.

Every row is a unit test against the Ad domain model or application service using in-memory fakes/stubs for ports (no database, network, or Kafka).

| ID | Scenario | Given | When | Then | Level |
|---|---|---|---|---|---|
| A-H01 | Create valid Ad with minimal fields | Authenticated caller (`u0001`), valid `category_id` and active `neighbourhood_id` (city `tehran`), empty optional fields | `CreateAd` is called | Ad created with non-nil UUID `id`, `owner_id = u0001`, `state = Published`, `current_version = 1`, `city_id = tehran`, `version = 1` snapshot, `created_at == updated_at` | Unit |
| A-H02 | Create valid Ad with full criteria and photos | Authenticated caller, valid root/child category, active neighbourhood in `tehran`, 2,000-rune Persian/emoji description, 10 photo URLs (each <= 2,048 runes), 10 target categories, 30 target neighbourhoods in `tehran`, `max_distance_km` in `{2, 5, 10}` | `CreateAd` is called | Ad and `AdVersion(v1)` created with all fields and `Criteria` preserved; `state = Published`, `version = 1` | Unit |
| A-H03 | Get existing Ad | Repository contains an Ad with `current_version = 2` and latest version snapshot | `GetAd` is called with the Ad's UUID | Returns the Ad aggregate and its latest `AdVersion` | Unit |
| A-H04 | Get historical Ad version | Repository contains `AdVersion(v1)` and `AdVersion(v2)` for an Ad | `GetAdVersion` is called with `(ad_id, 1)` | Returns the exact immutable `AdVersion(v1)` snapshot | Unit |
| A-H05 | List caller's Ads | Authenticated caller `u0001` owns 2 Ads (different `created_at` and `id` tie-break) and `u0002` owns 1 Ad | `ListMyAds` is called as `u0001` | Returns only `u0001`'s 2 `AdSummary` items ordered by `created_at DESC, id DESC` | Unit |
| A-H06 | List caller's Ads when empty | Authenticated caller owns no Ads | `ListMyAds` is called | Returns empty slice without error | Unit |
| A-E01 | Unauthenticated `CreateAd` / `ListMyAds` | Context has no authenticated caller (`x-user-id` missing) | `CreateAd` or `ListMyAds` is called | Rejected with unauthenticated error; repository is not called | Unit |
| A-E02 | Missing or invalid required fields | Empty `id`, empty `owner_id`, empty `category_id`, empty `neighbourhood_id`, or empty `city_id` | Domain `NewAd` or `CreateAd` is called | Rejected with field validation error (`INVALID_ARGUMENT` / `ValidationError`) | Unit |
| A-E03 | Description exceeds 2,000 Unicode runes | Description has 2,001 Unicode runes (multi-byte UTF-8) | `NewAd` / `CreateAd` is called | Rejected with validation error on `description`; 2,000 multi-byte runes (> 2,000 bytes) is accepted | Unit |
| A-E04 | Photo URLs exceed count or length, or empty item | `photo_urls` has 11 items, an empty/whitespace item, or an item with 2,049 Unicode runes | `NewAd` / `CreateAd` is called | Rejected with validation error on `photo_urls` | Unit |
| A-E05 | Criteria bounds violated | `target_category_ids` > 10, `target_neighbourhood_ids` > 30, empty item in criteria slices, or `max_distance_km` not in `{2, 5, 10}` (e.g. `0`, `3`, `15`, `-1`) | `NewAd` / `CreateAd` is called | Rejected with validation error on the offending `criteria.*` field | Unit |
| A-E06 | Unknown category in item or criteria | `category_id` or a `criteria.target_category_ids` entry is not in `TaxonomyCatalog` | `CreateAd` is called | Rejected with validation error on `category_id` / `criteria.target_category_ids`; repository is not called | Unit |
| A-E07 | Unknown or inactive neighbourhood | `neighbourhood_id` or a `criteria.target_neighbourhood_ids` entry does not exist or has `active = false` | `CreateAd` is called | Rejected with validation error on `neighbourhood_id` / `criteria.target_neighbourhood_ids`; repository is not called | Unit |
| A-E08 | Cross-city target neighbourhood in criteria | Item `neighbourhood_id` is in `tehran`, while `criteria.target_neighbourhood_ids` includes an active neighbourhood in `shiraz` | `CreateAd` is called | Rejected with validation error on `criteria.target_neighbourhood_ids` (single-city scope violated) | Unit |
| A-E09 | `GetAd` invalid UUID or not found | `ad_id` is not a valid UUID, or UUID does not exist in repository | `GetAd` is called | Invalid UUID -> validation error on `ad_id`; missing Ad -> `ErrAdNotFound` | Unit |
| A-E10 | `GetAdVersion` invalid input or not found | `ad_id` is invalid UUID, `version < 1`, or `(ad_id, version)` does not exist | `GetAdVersion` is called | Invalid input -> validation error on `ad_id`/`version`; missing version -> `ErrAdVersionNotFound` | Unit |

## Notes

- Slice 1 covers only `CreateAd`, `GetAd`, `GetAdVersion`, and `ListMyAds` without transactional outbox or Kafka events.
- `EditAd`, `PublishAd`, `HideAd`, `ClaimLock`, `ReleaseLock`, `CloseAd`, and Phase 2 states/commands will be added to this matrix in their respective slices.

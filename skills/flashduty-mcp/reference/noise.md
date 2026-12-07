# Flashduty alert noise analysis

Prereq: `SKILL.md` read.

## Route here when

"降噪 / 告警太多 / 噪音 / 静默 / 抑制 / 告警统计 / 故障统计 / noisy channel / alert noise / which alerts to tune or silence / alert or incident statistics / noise reduction" → this card. It measures incident and alert volume over time, the checks and resources that fire most, after-hours interruptions, acknowledgement and auto-close rates, and the channel's existing grouping, flapping, silence and inhibit settings. One incident's investigation is `reference/incident.md`; creating or changing silence and inhibit rules is `reference/toolsets/oncall-channels.md`.

Needs the `oncall-analytics` toolset (the `insight_*` tools) and, for rule lists, `oncall-channels`; enable them with `core`, e.g. `?toolsets=core,oncall-analytics,oncall-channels`.
Everything below only reads.

The insight tools take `since`/`until` in place of `start_time`/`end_time`; the range may be up to one year.
Members who are neither the account owner nor an admin only see channels they can access; other channels are left out silently, so a low count can mean missing access.

## 1. Pick the channel

`query_channels(name="<part of the name>")` gives `channel_id`. The same result shows the channel's noise settings:
`group` (how alerts merge into incidents: `method`, `equals` fields, `time_window` minutes), `flapping` (`max_changes` within `in_mins` mutes for `mute_mins`), `auto_resolve_mode`/`auto_resolve_timeout`.

## 2. Volume and rates

`insight_channel(channel_ids=[<id>], since="7d")` returns one row per channel:
- `total_alert_event_cnt` (raw events received), `total_alert_cnt` (alerts after deduplication), `total_incident_cnt` (incidents created). `noise_reduction_pct` is 100 × (1 − incidents ÷ raw events).
- `acknowledgement_pct`, `mean_seconds_to_ack`, `mean_seconds_to_close`, `total_incidents_auto_closed`, `total_interruptions`, `total_notifications`.
- Many incidents, almost all auto-closed and almost none acknowledged: alerts that fire and recover on their own. These are the first tuning candidates.

Options: `aggregate_unit="day"|"week"|"month"` for a trend (range of at least 24h; `day` allows at most 31 days) with `time_zone="Asia/Shanghai"` (IANA name, default UTC); `split_hours=true` splits each row into `work`, `sleep` and `off` hours. A missing bucket means zero.
Analytics data can lag the live incident list: if the last days return no rows while `query_incidents` finds incidents in the same channel and period, report that the statistics are not updated yet instead of reporting zero.
For a team instead of a channel use `insight_team(team_ids=[<id>], since=...)`.

## 3. Top offenders

`insight_alert-topk-by-label(channel_ids=[<id>], since="7d", label="check", k=10)`, then again with `label="resource"`.
Each item has `label`, `total_alert_cnt`, `total_alert_event_cnt`. The default order is by raw events; pass `orderby="total_alert_cnt"` to rank by distinct alerts. A check with few alerts but many events is flapping or re-firing; many alerts from one check across resources is a threshold problem.

## 4. Drill down

- Incidents of one check: `query_incidents(channel_ids="<id>", query="<word from the check>", since="7d")`.
- Per-incident handling: `insight_incident-list(channel_ids=[<id>], since="7d", limit=100)` gives `frequency`, `hours` (`work`/`sleep`/`off`), `closed_by` (`auto` or a person), `seconds_to_ack`, `seconds_to_close`, `notifications`. Page with `p` or the returned `search_after_ctx`.
- Raw events of one alert: `query_alert_events(alert_id="<id>")`.

## 5. Existing suppression

`channel_silence-rule-list(channel_id=<id>)` and `channel_inhibit-rule-list(channel_id=<id>)` list the rules already in place, enabled or not.

## Report

Give the numbers (window, counts, rates), the top checks/resources with their share of events, the after-hours share if asked, and for each offender one concrete change: fix the threshold at the source, group on a different field, raise flapping limits, or add a silence/inhibit rule. Create or change rules only when the user asks.

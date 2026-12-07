# Flashduty incident triage

Prereq: `SKILL.md` read.

## Route here when

"故障 / 事件 / 分诊 / 认领 / 汇总 / incident / outage / page / triage / investigate / summarize / what is going on / why is this alerting / which incidents are open" → this card. It finds an incident, reads its timeline, alerts and raw alert events, checks changes made just before it started, and looks up similar past incidents. A post-mortem draft is `reference/postmortem.md`; who gets paged is `reference/schedule.md`; volume and noise across many incidents is `reference/noise.md`.

Steps 1 to 5 use read tools of the default `core` toolset.
The write tools at the end are also in `core`, and the extra tools in the last section need the `oncall-incidents` toolset (`?toolsets=core,oncall-incidents` remote, `--toolsets core,oncall-incidents` local).
Read-only mode (`read_only=true` / `--read-only`) hides every write tool. Ack, close, update or comment on an incident only when the user asks.

## 1. Find the incident

| You have | Call |
|---|---|
| Full ID (24 hex chars) | `query_incidents(incident_ids="<id>")` |
| Short number from the UI or a notification (6 chars, e.g. `1107E1`) | `query_incidents(nums="1107E1", since="7d")` |
| Nothing specific | `query_incidents(progress="Triggered,Processing", since="24h")`, add `channel_ids` or `severity` to narrow |
| A keyword | `query_incidents(query="<word>", since="7d")` |

- `since`/`until` take relative durations (`"30m"`, `"24h"`, `"7d"`), RFC3339 with an offset, or unix seconds.
  The window is at most 31 days; `since="40d"` fails with `window of 960h0m0s exceeds the 31-day max`.
  Omitting both queries the last 30 days.
- `nums` only matches inside the window. For an incident older than 31 days you need its full `incident_id`.
- `query` matches whole words in title, labels and content. A partial phrase can return `total: 0` while a single word matches; retry with one distinctive word, or drop `query` and filter by `channel_ids`.
- Lists return `total`, and when more exist, `truncated: true` plus a `hint` with the next `page`. A `total` of 1000 is a cap ("1000 so far"): narrow the filters instead of paging.
- `progress` is `Triggered` (nobody acknowledged), `Processing` (acknowledged) or `Closed`.

Fields to read: `incident_id`, `num`, `title`, `progress`, `incident_severity`, `channel_id`/`channel_name`, `start_time`, `ack_time`, `close_time`, `alert_cnt`/`active_alert_cnt`, `labels`, `responders`, `root_cause`, `resolution`, `detail_url`.

## 2. Timeline

`query_incident_timeline(incident_ids="<id>")` returns every event with `type`, `created_at` and `creator_id`:
`i_new` created, `i_assign` assigned, `i_notify` notification sent, `i_ack` acknowledged, `i_comm` comment, `i_rslv` resolved, `i_r_*` field changes.
`creator_id: 0` is the system; an `i_rslv` with `detail.from: "event"` means the incident closed itself when its alerts recovered.
Resolve other IDs to names with `query_members(person_ids="<id>,<id>")`.

## 3. Alerts and raw events

- `query_incident_alerts(incident_ids="<id>", limit=100)`: each alert has `alert_id`, `title`, `alert_severity`, `alert_status` (`Ok` = recovered), `labels`, `event_cnt`, `start_time`, `last_time`. `limit` and `page` apply per incident.
- `labels` carry the source's context (host, check, resource, rule). Use them to name what is affected and as search terms for changes.
- `query_alert_events(alert_id="<alert_id>")` returns the raw events behind one alert (`event_status`, `event_time`, `labels`). Many events alternating between firing and `Ok` mean flapping.

## 4. Changes just before the start

`query_changes(since="<start_time minus 2h>", until="<start_time>", channel_ids="<channel_id>")`.
Write the bounds as RFC3339 with the offset taken from `start_time` (e.g. `2026-04-01T08:00:00-08:00`); a datetime without an offset is read in the server's local time zone.
Changes are often recorded without a channel or under another one: if the channel filter returns nothing, repeat without `channel_ids` and match titles and labels against the alert labels yourself.

## 5. Similar past incidents

`list_similar_incidents(incident_id="<id>", limit=5)` returns closed incidents of the same channel that resemble this one. Read their `root_cause` and `resolution`; an empty list means none found or the incident is not indexed yet.

## 6. Report

State: current `progress` and since when, scope (alert count, affected hosts/resources from labels), who is assigned or responding, changes found in the window, what similar incidents turned out to be, and the next step. Mark what you inferred versus what a tool returned.

## Write actions (only on request)

`ack_incident(incident_ids=...)`, `close_incident(incident_ids=...)`, `update_incident(incident_id=..., root_cause=..., resolution=...)`.
Who to page next: `reference/schedule.md`.

## More incident operations (`oncall-incidents`)

- Read: `incident_feed(incident_id="<id>", types=["i_comm"], limit=100)` pages the timeline by type (`created_at` in Unix milliseconds); `incident_war-room-list(incident_id="<id>")` lists linked chat war rooms.
- Write: `incident_comment(incident_ids=["<id>"], comment="...")`, `incident_assign(incident_id="<id>", assigned_to={"person_ids":[<id>]})`, `incident_merge(target_incident_id="<id>", source_incident_ids=["<id>"])`.
- `reference/toolsets/oncall-incidents.md` lists the rest of the toolset.

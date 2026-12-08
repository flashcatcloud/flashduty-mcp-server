# Flashduty post-incident review

Prereq: `SKILL.md` read.

## Route here when

"复盘 / 复盘报告 / 根因分析 / post-mortem / postmortem / post-incident review / RCA / incident review / response metrics (MTTA, MTTR) of one or several incidents" → this card. It gathers a timestamped timeline with actors, time to acknowledge and to close, responders, alerts and affected resources, changes before the start, recurrence from similar past incidents, and any existing post-mortem report and follow-up items. Live triage of an open incident is `reference/incident.md`.

Steps 1 to 5 use the default `core` toolset. Existing post-mortem reports and work items need `oncall-incidents`; metrics across many incidents need `oncall-analytics`.
Everything here reads; write the conclusions back only when the user asks.

## 1. The incident

`query_incidents(incident_ids="<id>")` (or `nums="<num>", since="30d"` when you only have the short number; see `reference/incident.md`).
Record `title`, `incident_severity`, `channel_name`, `start_time`, `ack_time`, `close_time`, `responders`, `impact`, `root_cause`, `resolution`, `post_mortem_id`, `has_unfinished_work_item`.
Time to acknowledge = `ack_time` − `start_time`; time to close = `close_time` − `start_time`. Times are RFC3339; `ack_time` or `close_time` is `0` when the incident was never acknowledged or is not closed.

## 2. Timeline

`query_incident_timeline(incident_ids="<id>")`: build the table from `created_at`, `type` and `creator_id`.
Key moments: `i_new` (detected), `i_notify` (who was notified, through what), `i_assign`, `i_ack`, `i_comm` (responder notes, often the best source of what was tried), `i_r_*` (field edits), `i_rslv`.
Resolve `creator_id` values with `query_members(person_ids="...")`; `0` is the system.
For a long timeline filtered by type, `incident_feed(incident_id="<id>", types=["i_comm","i_ack"], limit=100)` pages with `p` (`oncall-incidents`); its `created_at` is Unix milliseconds.

## 3. Alerts and scope

`query_incident_alerts(incident_ids="<id>", limit=100)`: alert titles, first and last `start_time`/`last_time`, `labels` naming hosts, services and checks. That is the technical scope; customer impact comes from `impact` or the user.

## 4. Trigger and recurrence

- `query_changes(since="<start_time minus 2h>", until="<start_time>")` for deployments and config changes just before the start (RFC3339 with offset).
- `list_similar_incidents(incident_id="<id>", limit=5)`: earlier incidents of the same kind and how they were resolved. A match with the same root cause is a recurrence; say so.

## 5. Existing report and follow-ups (`oncall-incidents`)

- When `post_mortem_id` is not empty: `incident_post-mortem-info(post_mortem_id="<id>")` returns `meta` (title, `status` `drafting`/`published`, authors), `basics` (highest severity, earliest start, latest close, total duration, responders with `assigned_at`/`acknowledged_at`), `content` and `follow_ups`.
- Reports for a channel or period: `incident_post-mortem-list(channel_ids=[<id>], since="30d")`.
- Action and follow-up items: `incident_work-item-list(incident_id="<id>")`.

## 6. Metrics across incidents (`oncall-analytics`)

`insight_incident-list(channel_ids=[<id>], since="30d", limit=100)` gives per incident `seconds_to_ack`, `seconds_to_close`, `closed_by`, `notifications`, `escalations`, `reassignments`, `hours` (`work`/`sleep`/`off`). Page with `p` or `search_after_ctx`.

## Draft

Summary, impact, timeline (with time zone), detection (what alerted and when), response (TTA, TTC, escalations), trigger and root cause, what went well or badly, follow-ups. Mark each root-cause statement as confirmed by data or as a hypothesis.

On request, write back with `update_incident(incident_id="<id>", root_cause="...", resolution="...", impact="...")`.

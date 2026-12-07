# Flashduty on-call and escalation

Prereq: `SKILL.md` read.

## Route here when

"值班 / 排班 / 谁在值班 / 下一班 / 分派策略 / 升级规则 / 通知谁 / on-call / who is on call / who gets paged / next shift / escalation / rotation" → this card. It reads a channel's escalation rules (layers, wait times, people, teams, schedules), the current and next shift of a schedule, and a member's own shifts. Changing schedules or escalation rules: `reference/toolsets/oncall-schedules.md`, `reference/toolsets/oncall-channels.md`.

Channel and escalation lookups are in the default `core` toolset.
Schedule shifts need the `oncall-schedules` toolset (`?toolsets=core,oncall-schedules` on the remote server, `--toolsets core,oncall-schedules` locally).

## Who gets paged for a channel

1. `query_channels(name="<part of the name>")` returns `channel_id` (substring match, case-insensitive).
2. `query_escalation_rules(channel_id=<id>)` returns `rules`. A new incident goes to the first `enabled` rule, in ascending `priority`, whose `time_filters` (empty = any time) and `filters` (empty = every incident) match it. For that rule read:
   - `layers`, in escalation order. Each layer has `escalate_window` (minutes to wait before the next layer), `max_times` (notifications in this layer) with `notify_step` (minutes between them), and `target`:
     - `person_ids`: members paged directly.
     - `team_ids`: teams; expand with `query_teams(team_ids="<id>")`.
     - `schedule_to_role_ids`: `{"<schedule_id>": [<role_id>, ...]}`; whoever is on shift in that schedule with one of those roles is paged.
     - `webhooks`: chat groups and bots that also receive the notification.
     - `by`: notification method per severity, or `follow_preference: true` for each person's own settings.
3. Resolve `person_ids` to names with `query_members(person_ids="<id>,<id>")`.

## Who is on shift now (`oncall-schedules`)

- `schedule_info(schedule_id=<id>, since="1h", until="+24h")`: `cur_oncall` is the shift in progress now and `next_oncall` the next staffed shift (both independent of the window; `null` when none within 45 days). Each has `start`/`end` (unix seconds) and `group.members`: a list of `{role_id, person_ids}`. Match `role_id` against the escalation rule's `schedule_to_role_ids`.
- `final_schedule` lists the merged shifts in the window; a shift whose `group` is `null` is a gap with nobody on call. The window is at most 45 days.
- `schedule_list(query="<name>", since="1h", until="+1h")` finds schedules by name or description. Without a time window, `cur_oncall` and `next_oncall` are `null`.
- `schedule_by-person(person_id=<id>)`: that member's `current` and `next` shift and the schedules they belong to. Get `person_id` from `query_members(name=...)` or `query_members(email=...)`.
- `schedule_self(since=..., until=...)`: the calling member's own schedules (with an app key, the key's owner).

## Answer

Name the people (not IDs), the schedule and shift end time, and the order: who is paged first and after how many minutes the next layer follows. Say so when a rule is disabled, a shift has a gap, or a layer targets only a webhook.
